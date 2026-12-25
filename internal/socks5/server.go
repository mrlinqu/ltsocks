// Package socks5 implements a small SOCKS5 CONNECT server with optional authentication.
package socks5

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/mrlinqu/ltsocks/internal/metrics"
)

const (
	version                 = 0x05
	commandConnect          = 0x01
	replySuccess            = 0x00
	replyGeneralFailure     = 0x01
	replyCommandUnsupported = 0x07
	replyAddressUnsupported = 0x08
)

// Options configures a SOCKS5 server. An empty UpstreamAddr enables direct dialing.
type Options struct {
	UpstreamAddr string
	DialTimeout  time.Duration
	Users        map[string]string
	RequireAuth  bool
	Metrics      *metrics.Metrics
}

// Server accepts SOCKS5 CONNECT requests and forwards their traffic.
type Server struct {
	options Options
	metrics *metrics.Metrics
}

// NewServer creates a server. A zero DialTimeout uses a ten second timeout.
func NewServer(options Options) *Server {
	if options.DialTimeout <= 0 {
		options.DialTimeout = 10 * time.Second
	}
	if options.Metrics == nil {
		options.Metrics = metrics.New()
	}
	users := make(map[string]string, len(options.Users))
	for username, password := range options.Users {
		users[username] = password
	}
	options.Users = users
	options.RequireAuth = options.RequireAuth || len(users) > 0
	return &Server{options: options, metrics: options.Metrics}
}

// Serve accepts connections until the listener returns an error.
func (s *Server) Serve(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("accept: %w", err)
		}
		s.metrics.ConnectionOpened()
		go s.handle(conn)
	}
}

func (s *Server) handle(client net.Conn) {
	started := time.Now()
	defer func() { s.metrics.ConnectionClosed(time.Since(started)) }()
	defer client.Close()
	clientAddr := client.RemoteAddr().String()
	localAddr := client.LocalAddr().String()
	slog.Debug("client connected", clientLogAttrs(clientAddr, "", s.options.RequireAuth, "local", localAddr)...)
	handshakeState, err := handshake(client, s.options.Users, s.options.RequireAuth)
	if handshakeState.authAttempted {
		s.metrics.AuthorizationAttempt(err == nil)
		if err != nil {
			slog.Warn("SOCKS5 authorization failed", "client", clientAddr, "username", handshakeState.username, "error", err)
		}
	}
	if err != nil {
		s.metrics.Handshake(false)
		s.metrics.Error("handshake")
		if !handshakeState.authAttempted {
			slog.Warn("SOCKS5 handshake failed", clientLogAttrs(clientAddr, "", s.options.RequireAuth, "error", err)...)
		}
		return
	}
	s.metrics.Handshake(true)
	username := handshakeState.username
	if username == "" {
		slog.Debug("SOCKS5 handshake completed", "client", clientAddr, "method", "no_auth")
	}

	target, command, err := readRequest(client)
	if err != nil {
		s.metrics.Request("unknown", "failure")
		s.metrics.Error("request")
		slog.Warn("SOCKS5 request failed", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "error", err)...)
		if isUnsupportedAddress(err) {
			if replyErr := writeReply(client, replyAddressUnsupported); replyErr != nil {
				slog.Warn("failed to send address error reply", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "error", replyErr)...)
			}
		}
		return
	}
	slog.Debug("SOCKS5 request received", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "command", commandName(command), "command_code", command, "target", target)...)
	commandMetric := "unsupported"
	if command == commandConnect {
		commandMetric = "connect"
	}
	if command != commandConnect {
		s.metrics.Request(commandMetric, "failure")
		s.metrics.Error("request")
		slog.Warn("unsupported SOCKS5 command", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "command", command)...)
		if err := writeReply(client, replyCommandUnsupported); err != nil {
			slog.Warn("failed to send command error reply", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "error", err)...)
		}
		return
	}

	slog.Debug("dialing target", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "target", target, "mode", dialMode(s.options.UpstreamAddr))...)
	remote, err := s.dial(target)
	if err != nil {
		s.metrics.Request(commandMetric, "failure")
		s.metrics.Error("dial")
		if replyErr := writeReply(client, replyGeneralFailure); replyErr != nil {
			slog.Warn("failed to send connection error reply", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "error", replyErr)...)
		}
		slog.Warn("target connection failed", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "target", target, "error", err)...)
		return
	}
	defer remote.Close()
	slog.Info("target connected", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "target", target, "via_upstream", s.options.UpstreamAddr != "")...)

	if err := writeReply(client, replySuccess); err != nil {
		s.metrics.Request(commandMetric, "failure")
		s.metrics.Error("reply")
		slog.Error("failed to send SOCKS5 reply", clientLogAttrs(clientAddr, username, s.options.RequireAuth, "error", err)...)
		return
	}
	s.metrics.Request(commandMetric, "success")
	proxy(client, remote, s.metrics, clientAddr, username, s.options.RequireAuth)
}

func clientLogAttrs(clientAddr, username string, includeUsername bool, extra ...any) []any {
	attrs := []any{"client", clientAddr}
	if includeUsername {
		attrs = append(attrs, "username", username)
	}
	return append(attrs, extra...)
}

func (s *Server) dial(target string) (net.Conn, error) {
	if s.options.UpstreamAddr != "" {
		return dialViaUpstream(s.options.UpstreamAddr, target, s.options.DialTimeout)
	}
	return net.DialTimeout("tcp", target, s.options.DialTimeout)
}

func proxy(client, remote net.Conn, collector *metrics.Metrics, clientAddr, username string, includeUsername bool) {
	errors := make(chan error, 2)
	copyDirection := func(direction string, dst, src net.Conn) {
		started := time.Now()
		bytesCopied, err := io.Copy(metricsWriter{writer: dst, metrics: collector, direction: direction}, src)
		if closeWriter, ok := dst.(interface{ CloseWrite() error }); ok {
			if closeErr := closeWriter.CloseWrite(); err == nil {
				err = closeErr
			}
		} else {
			_ = dst.Close()
		}
		if err != nil {
			collector.Error("proxy")
			slog.Warn("proxy direction ended with error", clientLogAttrs(clientAddr, username, includeUsername, "direction", direction, "bytes", bytesCopied, "duration", time.Since(started), "error", err)...)
		} else {
			slog.Debug("proxy direction completed", clientLogAttrs(clientAddr, username, includeUsername, "direction", direction, "bytes", bytesCopied, "duration", time.Since(started))...)
		}
		errors <- err
	}
	go copyDirection("target_to_client", client, remote)
	go copyDirection("client_to_target", remote, client)
	for range 2 {
		<-errors
	}
}

type metricsWriter struct {
	writer    net.Conn
	metrics   *metrics.Metrics
	direction string
}

func (w metricsWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.metrics.BytesTransferred(w.direction, int64(n))
	return n, err
}

func commandName(command byte) string {
	switch command {
	case commandConnect:
		return "connect"
	default:
		return "unknown"
	}
}

func dialMode(upstream string) string {
	if upstream == "" {
		return "direct"
	}
	return "upstream"
}

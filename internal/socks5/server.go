// Package socks5 implements a small SOCKS5 CONNECT server without authentication.
package socks5

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"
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
}

// Server accepts SOCKS5 CONNECT requests and forwards their traffic.
type Server struct {
	options Options
}

// NewServer creates a server. A zero DialTimeout uses a ten second timeout.
func NewServer(options Options) *Server {
	if options.DialTimeout <= 0 {
		options.DialTimeout = 10 * time.Second
	}
	return &Server{options: options}
}

// Serve accepts connections until the listener returns an error.
func (s *Server) Serve(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("accept: %w", err)
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(client net.Conn) {
	defer client.Close()
	remoteAddr := client.RemoteAddr().String()
	localAddr := client.LocalAddr().String()
	slog.Debug("client connected", "remote", remoteAddr, "local", localAddr)
	if err := handshake(client); err != nil {
		slog.Warn("SOCKS5 handshake failed", "remote", remoteAddr, "error", err)
		return
	}
	slog.Debug("SOCKS5 handshake completed", "remote", remoteAddr, "method", "no_auth")

	target, command, err := readRequest(client)
	if err != nil {
		slog.Warn("SOCKS5 request failed", "remote", remoteAddr, "error", err)
		if isUnsupportedAddress(err) {
			if replyErr := writeReply(client, replyAddressUnsupported); replyErr != nil {
				slog.Warn("failed to send address error reply", "remote", remoteAddr, "error", replyErr)
			}
		}
		return
	}
	slog.Debug("SOCKS5 request received", "remote", remoteAddr, "command", commandName(command), "command_code", command, "target", target)
	if command != commandConnect {
		slog.Warn("unsupported SOCKS5 command", "remote", remoteAddr, "command", command)
		if err := writeReply(client, replyCommandUnsupported); err != nil {
			slog.Warn("failed to send command error reply", "remote", remoteAddr, "error", err)
		}
		return
	}

	slog.Debug("dialing target", "target", target, "mode", dialMode(s.options.UpstreamAddr))
	remote, err := s.dial(target)
	if err != nil {
		if replyErr := writeReply(client, replyGeneralFailure); replyErr != nil {
			slog.Warn("failed to send connection error reply", "remote", remoteAddr, "error", replyErr)
		}
		slog.Warn("target connection failed", "target", target, "error", err)
		return
	}
	defer remote.Close()
	slog.Info("target connected", "remote", remoteAddr, "target", target, "via_upstream", s.options.UpstreamAddr != "")

	if err := writeReply(client, replySuccess); err != nil {
		slog.Error("failed to send SOCKS5 reply", "remote", remoteAddr, "error", err)
		return
	}
	proxy(client, remote)
}

func (s *Server) dial(target string) (net.Conn, error) {
	if s.options.UpstreamAddr != "" {
		return dialViaUpstream(s.options.UpstreamAddr, target, s.options.DialTimeout)
	}
	return net.DialTimeout("tcp", target, s.options.DialTimeout)
}

func proxy(client, remote net.Conn) {
	errors := make(chan error, 2)
	copyDirection := func(direction string, dst, src net.Conn) {
		started := time.Now()
		bytesCopied, err := io.Copy(dst, src)
		if closeWriter, ok := dst.(interface{ CloseWrite() error }); ok {
			if closeErr := closeWriter.CloseWrite(); err == nil {
				err = closeErr
			}
		} else {
			_ = dst.Close()
		}
		if err != nil {
			slog.Warn("proxy direction ended with error", "direction", direction, "bytes", bytesCopied, "duration", time.Since(started), "error", err)
		} else {
			slog.Debug("proxy direction completed", "direction", direction, "bytes", bytesCopied, "duration", time.Since(started))
		}
		errors <- err
	}
	go copyDirection("target_to_client", client, remote)
	go copyDirection("client_to_target", remote, client)
	for range 2 {
		<-errors
	}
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

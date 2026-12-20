// Package socks5 implements a small SOCKS5 CONNECT server without authentication.
package socks5

import (
	"fmt"
	"io"
	"log"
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
	if err := handshake(client); err != nil {
		log.Printf("SOCKS5 handshake: %v", err)
		return
	}

	target, command, err := readRequest(client)
	if err != nil {
		log.Printf("SOCKS5 request: %v", err)
		if isUnsupportedAddress(err) {
			_ = writeReply(client, replyAddressUnsupported)
		}
		return
	}
	if command != commandConnect {
		_ = writeReply(client, replyCommandUnsupported)
		log.Printf("unsupported SOCKS5 command: %d", command)
		return
	}

	remote, err := s.dial(target)
	if err != nil {
		_ = writeReply(client, replyGeneralFailure)
		log.Printf("dial %s: %v", target, err)
		return
	}
	defer remote.Close()

	if err := writeReply(client, replySuccess); err != nil {
		log.Printf("SOCKS5 reply: %v", err)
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
	copyDirection := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		if closeWriter, ok := dst.(interface{ CloseWrite() error }); ok {
			if closeErr := closeWriter.CloseWrite(); err == nil {
				err = closeErr
			}
		} else {
			_ = dst.Close()
		}
		errors <- err
	}
	go copyDirection(client, remote)
	go copyDirection(remote, client)
	for range 2 {
		if err := <-errors; err != nil {
			log.Printf("proxy copy: %v", err)
		}
	}
}

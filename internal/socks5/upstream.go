package socks5

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

func dialViaUpstream(upstream, target string, timeout time.Duration) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", upstream, timeout)
	if err != nil {
		return nil, fmt.Errorf("dial upstream: %w", err)
	}
	if err := upstreamHandshake(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("upstream handshake: %w", err)
	}
	if err := upstreamConnect(conn, target); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("upstream CONNECT: %w", err)
	}
	return conn, nil
}

func upstreamHandshake(conn net.Conn) error {
	if err := writeAll(conn, []byte{version, 1, 0}); err != nil {
		return err
	}
	response := make([]byte, 2)
	if _, err := io.ReadFull(conn, response); err != nil {
		return err
	}
	if response[0] != version || response[1] != 0 {
		return fmt.Errorf("upstream rejected no-authentication method: %v", response)
	}
	return nil
}

func upstreamConnect(conn net.Conn, target string) error {
	host, portText, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return fmt.Errorf("invalid target port: %w", err)
	}
	request := []byte{version, commandConnect, 0}
	ip := net.ParseIP(host)
	switch {
	case ip != nil && ip.To4() != nil:
		request = append(request, addressIPv4)
		request = append(request, ip.To4()...)
	case ip != nil:
		request = append(request, addressIPv6)
		request = append(request, ip.To16()...)
	default:
		if len(host) == 0 || len(host) > 255 {
			return fmt.Errorf("domain name length must be between 1 and 255 bytes")
		}
		request = append(request, addressDomain, byte(len(host)))
		request = append(request, host...)
	}
	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, uint16(port))
	request = append(request, portBytes...)
	if err := writeAll(conn, request); err != nil {
		return err
	}
	response := make([]byte, 4)
	if _, err := io.ReadFull(conn, response); err != nil {
		return err
	}
	if response[0] != version {
		return fmt.Errorf("invalid upstream response version: %d", response[0])
	}
	if response[1] != replySuccess {
		return fmt.Errorf("upstream rejected connection: reply=%d", response[1])
	}
	switch response[3] {
	case addressIPv4:
		_, err = io.CopyN(io.Discard, conn, net.IPv4len+2)
	case addressIPv6:
		_, err = io.CopyN(io.Discard, conn, net.IPv6len+2)
	case addressDomain:
		length := []byte{0}
		if _, err = io.ReadFull(conn, length); err == nil {
			_, err = io.CopyN(io.Discard, conn, int64(length[0])+2)
		}
	default:
		return fmt.Errorf("unknown upstream address type: %d", response[3])
	}
	return err
}

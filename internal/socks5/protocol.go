package socks5

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
)

const (
	addressIPv4   = 0x01
	addressDomain = 0x03
	addressIPv6   = 0x04
)

var errUnsupportedAddress = errors.New("unsupported SOCKS5 address type")

func isUnsupportedAddress(err error) bool { return errors.Is(err, errUnsupportedAddress) }

func handshake(conn net.Conn) error {
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return err
	}
	if header[0] != version {
		return fmt.Errorf("unsupported version: %d", header[0])
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return err
	}
	for _, method := range methods {
		if method == 0x00 {
			return writeAll(conn, []byte{version, 0x00})
		}
	}
	_ = writeAll(conn, []byte{version, 0xff})
	return errors.New("client did not offer no-authentication method")
}

func readRequest(conn net.Conn) (target string, command byte, err error) {
	header := make([]byte, 4)
	if _, err = io.ReadFull(conn, header); err != nil {
		return "", 0, err
	}
	if header[0] != version {
		return "", 0, fmt.Errorf("invalid request version: %d", header[0])
	}
	command = header[1]
	var host string
	switch header[3] {
	case addressIPv4:
		address := make([]byte, net.IPv4len)
		if _, err = io.ReadFull(conn, address); err != nil {
			return "", 0, err
		}
		host = net.IP(address).String()
	case addressIPv6:
		address := make([]byte, net.IPv6len)
		if _, err = io.ReadFull(conn, address); err != nil {
			return "", 0, err
		}
		host = net.IP(address).String()
	case addressDomain:
		length := []byte{0}
		if _, err = io.ReadFull(conn, length); err != nil {
			return "", 0, err
		}
		name := make([]byte, int(length[0]))
		if _, err = io.ReadFull(conn, name); err != nil {
			return "", 0, err
		}
		host = string(name)
	default:
		return "", 0, fmt.Errorf("%w: %d", errUnsupportedAddress, header[3])
	}
	portBytes := make([]byte, 2)
	if _, err = io.ReadFull(conn, portBytes); err != nil {
		return "", 0, err
	}
	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(portBytes)))), command, nil
}

func writeReply(conn net.Conn, reply byte) error {
	return writeAll(conn, []byte{version, reply, 0, addressIPv4, 0, 0, 0, 0, 0, 0})
}

func writeAll(writer io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := writer.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

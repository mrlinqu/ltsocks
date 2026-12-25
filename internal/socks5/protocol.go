package socks5

import (
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
)

const (
	addressIPv4    = 0x01
	addressDomain  = 0x03
	addressIPv6    = 0x04
	methodNoAuth   = 0x00
	methodUserPass = 0x02
)

var errUnsupportedAddress = errors.New("unsupported SOCKS5 address type")

type handshakeResult struct {
	authAttempted bool
	username      string
}

func isUnsupportedAddress(err error) bool { return errors.Is(err, errUnsupportedAddress) }

func handshake(conn net.Conn, users map[string]string, requireAuth bool) (handshakeResult, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return handshakeResult{}, err
	}
	if header[0] != version {
		return handshakeResult{}, fmt.Errorf("unsupported version: %d", header[0])
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return handshakeResult{}, err
	}

	wantedMethod := byte(methodNoAuth)
	if requireAuth {
		wantedMethod = methodUserPass
	}
	for _, method := range methods {
		if method == wantedMethod {
			if err := writeAll(conn, []byte{version, wantedMethod}); err != nil {
				return handshakeResult{authAttempted: requireAuth}, err
			}
			if !requireAuth {
				return handshakeResult{}, nil
			}
			username, err := authenticate(conn, users)
			return handshakeResult{authAttempted: true, username: username}, err
		}
	}
	if err := writeAll(conn, []byte{version, 0xff}); err != nil {
		return handshakeResult{authAttempted: requireAuth}, err
	}
	if requireAuth {
		return handshakeResult{authAttempted: true}, errors.New("client did not offer username/password authentication")
	}
	return handshakeResult{}, errors.New("client did not offer no-authentication method")
}

func authenticate(conn net.Conn, users map[string]string) (string, error) {
	var username []byte
	fail := func(err error) (string, error) {
		if replyErr := writeAll(conn, []byte{0x01, 0x01}); replyErr != nil {
			return string(username), fmt.Errorf("%w (failed to send authentication response: %v)", err, replyErr)
		}
		return string(username), err
	}

	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return fail(fmt.Errorf("read username/password request: %w", err))
	}
	if header[0] != 0x01 {
		return fail(fmt.Errorf("unsupported username/password version: %d", header[0]))
	}
	if header[1] == 0 {
		return fail(errors.New("empty username"))
	}
	username = make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, username); err != nil {
		return fail(fmt.Errorf("read username: %w", err))
	}
	passwordLength := []byte{0}
	if _, err := io.ReadFull(conn, passwordLength); err != nil {
		return fail(fmt.Errorf("read password length: %w", err))
	}
	if passwordLength[0] == 0 {
		return fail(errors.New("empty password"))
	}
	password := make([]byte, int(passwordLength[0]))
	if _, err := io.ReadFull(conn, password); err != nil {
		return fail(fmt.Errorf("read password: %w", err))
	}

	expectedPassword, knownUser := users[string(username)]
	passwordMatches := subtle.ConstantTimeCompare(password, []byte(expectedPassword))
	if !knownUser || passwordMatches != 1 {
		return fail(errors.New("invalid username or password"))
	}
	if err := writeAll(conn, []byte{0x01, 0x00}); err != nil {
		return string(username), fmt.Errorf("send successful authentication response: %w", err)
	}
	return string(username), nil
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

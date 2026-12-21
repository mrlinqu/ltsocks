package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadUsersFile reads username:password entries, one per line. The first colon
// separates username and password; subsequent colons belong to the password.
func LoadUsersFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open users file: %w", err)
	}
	defer file.Close()

	users := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		username, password, hasSeparator := strings.Cut(line, ":")
		if !hasSeparator || username == "" || password == "" {
			return nil, fmt.Errorf("users file line %d: expected non-empty username:password", lineNumber)
		}
		if len(username) > 255 || len(password) > 255 {
			return nil, fmt.Errorf("users file line %d: username and password must be at most 255 bytes", lineNumber)
		}
		if _, exists := users[username]; exists {
			return nil, fmt.Errorf("users file line %d: duplicate username", lineNumber)
		}
		users[username] = password
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read users file: %w", err)
	}
	if len(users) == 0 {
		return nil, fmt.Errorf("users file contains no users")
	}
	return users, nil
}

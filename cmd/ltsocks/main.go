package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"github.com/mrlinqu/ltsocks/internal/socks5"
)

func main() {
	listen := flag.String("listen", envOrDefault("LISTEN", "0.0.0.0:1080"), "TCP address to listen on (env: LISTEN)")
	upstream := flag.String("upstream", envOrDefault("UPSTREAM", ""), "upstream SOCKS5 proxy address (env: UPSTREAM)")
	logLevel := flag.String("log-level", envOrDefault("LOG_LEVEL", "info"), "minimum log level: debug, info, warn, or error (env: LOG_LEVEL)")
	flag.Parse()

	level, err := parseLogLevel(*logLevel)
	if err != nil {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		logger.Error("invalid log level", "value", *logLevel, "error", err)
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		slog.Error("failed to listen", "address", *listen, "error", err)
		os.Exit(1)
	}
	defer listener.Close()

	server := socks5.NewServer(socks5.Options{
		UpstreamAddr: *upstream,
		DialTimeout:  10 * time.Second,
	})
	slog.Info("SOCKS5 server started", "listen", *listen, "upstream", *upstream)
	if err := server.Serve(listener); err != nil {
		slog.Error("SOCKS5 server stopped", "error", err)
		os.Exit(1)
	}
}

func parseLogLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("expected debug, info, warn, or error")
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mrlinqu/ltsocks/internal/buildinfo"
	"github.com/mrlinqu/ltsocks/internal/config"
	"github.com/mrlinqu/ltsocks/internal/metrics"
	"github.com/mrlinqu/ltsocks/internal/socks5"
)

func main() {
	listen := flag.String("listen", envOrDefault("LISTEN", "0.0.0.0:1080"), "TCP address to listen on (env: LISTEN)")
	upstream := flag.String("upstream", envOrDefault("UPSTREAM", ""), "upstream SOCKS5 proxy address (env: UPSTREAM)")
	usersFile := flag.String("users-file", envOrDefault("SOCKS5_USERS_FILE", ""), "path to username:password file (env: SOCKS5_USERS_FILE; empty disables authentication)")
	logLevel := flag.String("log-level", envOrDefault("LOG_LEVEL", "info"), "minimum log level: debug, info, warn, or error (env: LOG_LEVEL)")
	metricsListen := flag.String("metrics-listen", envOrDefault("METRICS_LISTEN", "127.0.0.1:9090"), "Prometheus metrics HTTP address; empty disables metrics (env: METRICS_LISTEN)")
	showVersion := flag.Bool("version", false, "print build metadata and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("%s version=%s commit=%s build_date=%s\n", buildinfo.ProjectID, buildinfo.Version, buildinfo.CommitSHA, buildinfo.BuildDate)
		return
	}

	level, err := parseLogLevel(*logLevel)
	if err != nil {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		logger.Error("invalid log level", "value", *logLevel, "error", err)
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
	var users map[string]string
	if *usersFile != "" {
		users, err = config.LoadUsersFile(*usersFile)
		if err != nil {
			slog.Error("failed to load SOCKS5 users file", "path", *usersFile, "error", err)
			os.Exit(2)
		}
		if len(users) == 0 {
			slog.Warn("SOCKS5 users file is empty; authentication is required but no user can authenticate", "path", *usersFile)
		}
	}

	metricsCollector := metrics.New()
	if *metricsListen != "" {
		metricsListener, err := net.Listen("tcp", *metricsListen)
		if err != nil {
			slog.Error("failed to listen for metrics", "address", *metricsListen, "error", err)
			os.Exit(1)
		}
		metricsServer := &http.Server{
			Handler:           metricsCollector.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			if err := metricsServer.Serve(metricsListener); err != nil && err != http.ErrServerClosed {
				slog.Error("metrics server stopped", "error", err)
			}
		}()
		slog.Info("Prometheus metrics endpoint started", "address", *metricsListen, "path", "/metrics")
	}

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		slog.Error("failed to listen", "address", *listen, "error", err)
		os.Exit(1)
	}
	defer listener.Close()

	server := socks5.NewServer(socks5.Options{
		UpstreamAddr: *upstream,
		DialTimeout:  10 * time.Second,
		Users:        users,
		RequireAuth:  *usersFile != "",
		Metrics:      metricsCollector,
	})
	slog.Info("SOCKS5 server started", "listen", *listen, "upstream", *upstream,
		"authentication_required", *usersFile != "", "authentication_user_count", len(users),
		"project_id", buildinfo.ProjectID, "version", buildinfo.Version,
		"commit_sha", buildinfo.CommitSHA, "build_date", buildinfo.BuildDate)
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

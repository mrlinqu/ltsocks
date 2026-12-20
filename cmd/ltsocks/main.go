package main

import (
	"flag"
	"log"
	"net"
	"os"
	"time"

	"github.com/mrlinqu/ltsocks/internal/socks5"
)

func main() {
	listen := flag.String("listen", envOrDefault("LISTEN", "0.0.0.0:1080"), "TCP address to listen on (env: LISTEN)")
	upstream := flag.String("upstream", envOrDefault("UPSTREAM", ""), "upstream SOCKS5 proxy address (env: UPSTREAM)")
	flag.Parse()

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	server := socks5.NewServer(socks5.Options{
		UpstreamAddr: *upstream,
		DialTimeout:  10 * time.Second,
	})
	log.Printf("SOCKS5 server listening on %s, upstream=%q", *listen, *upstream)
	if err := server.Serve(listener); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

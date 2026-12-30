package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"tailscale.com/tsnet"
)

func main() {
	if err := run(); err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	defaultStateDir, err := defaultStateDir()
	if err != nil {
		return err
	}
	defaultTimeout, err := durationEnv("TSNET_DIAL_TIMEOUT", 10*time.Second)
	if err != nil {
		return err
	}
	defaultEphemeral, err := boolEnv("TSNET_EPHEMERAL", false)
	if err != nil {
		return err
	}

	hostname := flag.String("hostname", envOr("TSNET_HOSTNAME", "mac-ssh"), "Tailnet node hostname")
	stateDir := flag.String("state-dir", envOr("TSNET_STATE_DIR", defaultStateDir), "tsnet state directory")
	listenAddr := flag.String("listen", envOr("TSNET_LISTEN", ":22"), "Tailnet TCP listen address")
	target := flag.String("target", envOr("TSNET_TARGET", "127.0.0.1:22"), "local TCP target")
	dialTimeout := flag.Duration("dial-timeout", defaultTimeout, "upstream dial timeout")
	ephemeral := flag.Bool("ephemeral", defaultEphemeral, "register an ephemeral Tailnet node")
	flag.Parse()

	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flag.Args())
	}
	if *dialTimeout <= 0 {
		return fmt.Errorf("dial-timeout must be positive")
	}
	if err := os.MkdirAll(*stateDir, 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if err := os.Chmod(*stateDir, 0o700); err != nil {
		return fmt.Errorf("set state directory permissions: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &tsnet.Server{
		Dir:       *stateDir,
		Hostname:  *hostname,
		AuthKey:   os.Getenv("TS_AUTHKEY"),
		Ephemeral: *ephemeral,
	}
	// Start explicitly so a Listen error can be followed by a safe Close.
	if err := srv.Start(); err != nil {
		return fmt.Errorf("start tsnet: %w", err)
	}

	ln, err := srv.Listen("tcp", *listenAddr)
	if err != nil {
		_ = srv.Close()
		return fmt.Errorf("listen on tailnet: %w", err)
	}

	dialer := &net.Dialer{Timeout: *dialTimeout}
	forwarder := &Forwarder{
		Target:      *target,
		DialContext: dialer.DialContext,
	}
	serveErr := forwarder.Serve(ctx, ln)
	_ = ln.Close()
	serverErr := srv.Close()
	if serveErr != nil {
		return fmt.Errorf("serve: %w", serveErr)
	}
	if serverErr != nil {
		return fmt.Errorf("close tsnet: %w", serverErr)
	}
	return nil
}

func defaultStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "tsnet-ssh-forward"), nil
	}
	return filepath.Join(home, ".local", "share", "tsnet-ssh-forward"), nil
}

func envOr(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return duration, nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

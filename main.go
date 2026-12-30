package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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

	// Wait until the node is running before querying its status. Otherwise,
	// Status can return before the Tailscale IP addresses are available.
	if _, err := srv.Up(ctx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("wait for tsnet: %w", err)
	}

	ln, err := srv.Listen("tcp", *listenAddr)
	if err != nil {
		_ = srv.Close()
		return fmt.Errorf("listen on tailnet: %w", err)
	}
	logNodeStatus(ctx, srv, *hostname)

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

func logNodeStatus(ctx context.Context, srv *tsnet.Server, hostname string) {
	statusCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	lc, err := srv.LocalClient()
	if err != nil {
		log.Printf("warning: local client: %v", err)
		return
	}
	st, err := lc.Status(statusCtx)
	if err != nil {
		log.Printf("warning: node status: %v", err)
		return
	}
	if st == nil || st.Self == nil {
		log.Printf("warning: node status unavailable")
		return
	}

	ip := firstIPv4(st.TailscaleIPs, st.Self.TailscaleIPs)
	if ip == "" {
		log.Printf("warning: node status has no IPv4 address")
		return
	}
	dns := strings.TrimSuffix(st.Self.DNSName, ".")
	log.Printf("STATUS online ip=%s dns=%s hostname=%s", ip, dns, hostname)
}

func firstIPv4(addressGroups ...[]netip.Addr) string {
	for _, addresses := range addressGroups {
		for _, address := range addresses {
			if address.Is4() {
				return address.String()
			}
		}
	}
	return ""
}

func defaultStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "tailssh"), nil
	}
	return filepath.Join(home, ".local", "share", "tailssh"), nil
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

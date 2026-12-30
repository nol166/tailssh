package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testTimeout = 5 * time.Second

type testServer struct {
	addr   string
	ln     net.Listener
	cancel context.CancelFunc
	done   chan struct{}
	wg     sync.WaitGroup
}

func startTestServer(t *testing.T, handler func(net.Conn)) *testServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for test upstream: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	server := &testServer{
		addr:   ln.Addr().String(),
		ln:     ln,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go func() {
		defer close(server.done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			server.wg.Add(1)
			go func(conn net.Conn) {
				defer server.wg.Done()
				defer conn.Close()
				stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
				defer stopClose()
				handler(conn)
			}(conn)
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = ln.Close()
		select {
		case <-server.done:
		case <-time.After(testTimeout):
			t.Errorf("test upstream accept loop did not stop")
			return
		}
		server.wg.Wait()
	})
	return server
}

func echoHandler(conn net.Conn) {
	_, _ = io.Copy(conn, conn)
}

type runningForwarder struct {
	addr   string
	ln     net.Listener
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

func startTestForwarder(
	t *testing.T,
	target string,
	dial func(context.Context, string, string) (net.Conn, error),
) *runningForwarder {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for test forwarder: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	forwarder := &Forwarder{
		Target:      target,
		DialContext: dial,
		Logger:      log.New(io.Discard, "", 0),
	}
	running := &runningForwarder{
		addr:   ln.Addr().String(),
		ln:     ln,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go func() {
		running.err = forwarder.Serve(ctx, ln)
		close(running.done)
	}()
	t.Cleanup(func() {
		cancel()
		_ = ln.Close()
		select {
		case <-running.done:
		case <-time.After(testTimeout):
			t.Errorf("forwarder did not stop")
			return
		}
		if running.err != nil {
			t.Errorf("forwarder Serve returned %v", running.err)
		}
	})
	return running
}

func (r *runningForwarder) wait(t *testing.T) error {
	t.Helper()
	select {
	case <-r.done:
		return r.err
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for forwarder")
		return nil
	}
}

func dialClient(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, testTimeout)
	if err != nil {
		t.Fatalf("dial test forwarder: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(testTimeout)); err != nil {
		_ = conn.Close()
		t.Fatalf("set test client deadline: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func assertEcho(t *testing.T, conn net.Conn, message string) {
	t.Helper()
	if _, err := io.WriteString(conn, message); err != nil {
		t.Fatalf("write echo request: %v", err)
	}
	response := make([]byte, len(message))
	if _, err := io.ReadFull(conn, response); err != nil {
		t.Fatalf("read echo response: %v", err)
	}
	if string(response) != message {
		t.Fatalf("echo response = %q, want %q", response, message)
	}
}

func TestForwarderBidirectionalEcho(t *testing.T) {
	upstream := startTestServer(t, echoHandler)
	forwarder := startTestForwarder(t, upstream.addr, nil)
	client := dialClient(t, forwarder.addr)

	assertEcho(t, client, "first message")
	assertEcho(t, client, "second message")
}

func TestForwarderHalfClose(t *testing.T) {
	upstream := startTestServer(t, func(conn net.Conn) {
		request, err := io.ReadAll(conn)
		if err != nil {
			return
		}
		_, _ = conn.Write(append([]byte("reply:"), request...))
	})
	forwarder := startTestForwarder(t, upstream.addr, nil)
	client := dialClient(t, forwarder.addr)
	tcpClient, ok := client.(*net.TCPConn)
	if !ok {
		t.Fatalf("test client is %T, want *net.TCPConn", client)
	}

	if _, err := io.WriteString(client, "ping"); err != nil {
		t.Fatalf("write half-close request: %v", err)
	}
	if err := tcpClient.CloseWrite(); err != nil {
		t.Fatalf("close client write side: %v", err)
	}
	response, err := io.ReadAll(client)
	if err != nil {
		t.Fatalf("read half-close response: %v", err)
	}
	if string(response) != "reply:ping" {
		t.Fatalf("half-close response = %q, want %q", response, "reply:ping")
	}
}

func TestForwarderDialFailureKeepsAccepting(t *testing.T) {
	upstream := startTestServer(t, echoHandler)
	var dials atomic.Int32
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if dials.Add(1) == 1 {
			return nil, errors.New("injected dial failure")
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	forwarder := startTestForwarder(t, upstream.addr, dial)

	first := dialClient(t, forwarder.addr)
	var oneByte [1]byte
	n, err := first.Read(oneByte[:])
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("first connection read = (%d, %v), want clean EOF", n, err)
	}
	_ = first.Close()

	second := dialClient(t, forwarder.addr)
	assertEcho(t, second, "after failure")
	if got := dials.Load(); got != 2 {
		t.Fatalf("dial count = %d, want 2", got)
	}
}

func TestForwarderGracefulCancellation(t *testing.T) {
	upstream := startTestServer(t, echoHandler)
	forwarder := startTestForwarder(t, upstream.addr, nil)
	client := dialClient(t, forwarder.addr)
	assertEcho(t, client, "before cancellation")

	forwarder.cancel()
	if err := forwarder.wait(t); err != nil {
		t.Fatalf("Serve returned %v after cancellation, want nil", err)
	}
	if conn, err := net.DialTimeout("tcp", forwarder.addr, testTimeout); err == nil {
		_ = conn.Close()
		t.Fatal("listener still accepts connections after cancellation")
	}

	var oneByte [1]byte
	n, err := client.Read(oneByte[:])
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("active connection read = (%d, %v), want clean EOF", n, err)
	}
}

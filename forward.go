package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
)

// Forwarder accepts TCP connections and forwards them to Target.
// DialContext and Logger are optional; nil values select a direct TCP dialer
// and the standard logger, respectively.
type Forwarder struct {
	Target      string
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	Logger      *log.Logger
}

// Serve accepts connections until the listener fails or ctx is canceled.
// Cancellation closes the listener and active connections, then waits for
// connection handlers to finish.
func (f *Forwarder) Serve(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return errors.New("forwarder: nil listener")
	}

	dial := f.DialContext
	if dial == nil {
		dialer := &net.Dialer{}
		dial = dialer.DialContext
	}
	logger := f.Logger
	if logger == nil {
		logger = log.Default()
	}

	serveCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Closing a listener unblocks Accept. AfterFunc also handles a context
	// that is already canceled when Serve begins.
	stopAccept := context.AfterFunc(ctx, func() {
		_ = ln.Close()
	})
	defer stopAccept()

	var handlers sync.WaitGroup
	defer func() {
		cancel()
		handlers.Wait()
	}()

	for {
		client, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		handlers.Add(1)
		go func() {
			defer handlers.Done()
			f.handle(serveCtx, client, dial, logger)
		}()
	}
}

func (f *Forwarder) handle(
	ctx context.Context,
	client net.Conn,
	dial func(context.Context, string, string) (net.Conn, error),
	logger *log.Logger,
) {
	peer := "<unknown>"
	if addr := client.RemoteAddr(); addr != nil {
		peer = addr.String()
	}

	upstream, err := dial(ctx, "tcp", f.Target)
	if err != nil {
		logger.Printf("dial peer=%s target=%s error=%v", peer, f.Target, err)
		_ = client.Close()
		return
	}
	defer upstream.Close()
	defer client.Close()

	// Closing both sides also unblocks io.Copy when cancellation occurs while
	// a connection is idle.
	stopClose := context.AfterFunc(ctx, func() {
		_ = client.Close()
		_ = upstream.Close()
	})
	defer stopClose()

	logger.Printf("connect peer=%s", peer)

	var wg sync.WaitGroup
	var upResult, downResult copyResult
	wg.Add(2)
	go func() {
		defer wg.Done()
		upResult = copyWithHalfClose(upstream, client)
	}()
	go func() {
		defer wg.Done()
		downResult = copyWithHalfClose(client, upstream)
	}()
	wg.Wait()

	if upResult.err != nil && ctx.Err() == nil {
		logger.Printf("copy peer=%s direction=up error=%v", peer, upResult.err)
	}
	if downResult.err != nil && ctx.Err() == nil {
		logger.Printf("copy peer=%s direction=down error=%v", peer, downResult.err)
	}
	logger.Printf(
		"disconnect peer=%s up_bytes=%d down_bytes=%d",
		peer, upResult.bytes, downResult.bytes,
	)
}

type copyResult struct {
	bytes int64
	err   error
}

// copyWithHalfClose copies one direction and propagates EOF to the
// destination when the connection supports TCP half-close.
func copyWithHalfClose(dst, src net.Conn) copyResult {
	n, err := io.Copy(dst, src)
	if closeWriter, ok := dst.(interface{ CloseWrite() error }); ok {
		if closeErr := closeWriter.CloseWrite(); err == nil {
			err = closeErr
		}
	}
	return copyResult{bytes: n, err: err}
}

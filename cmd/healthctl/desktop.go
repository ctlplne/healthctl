package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The native launcher requests orderly shutdown by removing a private file.
// There is no HTTP shutdown endpoint and the launcher never signals a saved PID.
func desktopServe(ctx context.Context, stop context.CancelFunc, server *http.Server, folder string) error {
	if !filepath.IsAbs(folder) || server.TLSConfig != nil {
		return errors.New("invalid desktop runtime")
	}
	host, _, err := net.SplitHostPort(server.Addr)
	if err != nil || host != "127.0.0.1" {
		return errors.New("desktop requires loopback")
	}
	listener, err := net.Listen("tcp4", server.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	request := filepath.Join(folder, "requested")
	nonce, err := os.ReadFile(request)
	if err != nil || len(nonce) != 32 {
		return errors.New("invalid launch request")
	}
	ready := filepath.Join(folder, "listening")
	if err = os.WriteFile(ready, []byte(listener.Addr().String()), 0600); err != nil {
		return err
	}
	defer os.Remove(ready)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
			case <-tick.C:
				value, err := os.ReadFile(request)
				if err == nil && string(value) == string(nonce) {
					continue
				}
				stop()
			}
			timeout, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			server.Shutdown(timeout)
			return
		}
	}()
	err = server.Serve(listener)
	stop()
	<-done
	return err
}

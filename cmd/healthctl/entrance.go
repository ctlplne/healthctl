package main

import (
	"context"
	"io"
	"net"
	"time"
)

// The hospital profile publishes only this process on host loopback. It has
// no keys or database network. The TLS connection terminates at the app.
func serveEntrance(ctx context.Context) error {
	listener, err := net.Listen("tcp", ":9443")
	if err != nil {
		return err
	}
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	active := make(chan struct{}, 128)
	for {
		source, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case active <- struct{}{}:
			go func() {
				defer func() { <-active }()
				defer source.Close()
				d := net.Dialer{Timeout: 3 * time.Second}
				target, err := d.DialContext(ctx, "tcp", "app:8443")
				if err != nil {
					return
				}
				defer target.Close()
				deadline := time.Now().Add(15 * time.Minute)
				source.SetDeadline(deadline)
				target.SetDeadline(deadline)
				done := make(chan struct{}, 2)
				copyStream := func(dst, src net.Conn) { _, _ = io.Copy(dst, src); done <- struct{}{} }
				go copyStream(source, target)
				go copyStream(target, source)
				select {
				case <-done:
				case <-ctx.Done():
				}
			}()
		default:
			source.Close()
		}
	}
}

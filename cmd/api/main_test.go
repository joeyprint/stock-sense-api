package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeShutdown(t *testing.T) {
	testCases := []struct {
		name            string
		requestTime     time.Duration
		shutdownTimeout time.Duration
		wantFinished    bool
	}{
		{"running request gets its full response", 200 * time.Millisecond, 5 * time.Second, true},
		{"request slower than the limit is cut off", 5 * time.Second, 100 * time.Millisecond, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			started := make(chan struct{})
			httpServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				select {
				case <-time.After(testCase.requestTime):
					_, _ = io.WriteString(w, "done")
				case <-r.Context().Done():
				}
			})}
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			served := make(chan error, 1)
			go func() { served <- serve(ctx, httpServer, listener, testCase.shutdownTimeout) }()

			body := make(chan string, 1)
			go func() {
				resp, err := http.Get("http://" + listener.Addr().String())
				if err != nil {
					body <- ""
					return
				}
				defer resp.Body.Close()
				content, _ := io.ReadAll(resp.Body)
				body <- string(content)
			}()
			<-started
			stop()

			err = <-served
			if testCase.wantFinished {
				if err != nil {
					t.Fatalf("serve = %v, want nil", err)
				}
				if got := <-body; got != "done" {
					t.Fatalf("body = %q, want the full response", got)
				}
				return
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("serve = %v, want deadline exceeded", err)
			}
			if got := <-body; got != "" {
				t.Fatalf("body = %q, want a cut-off request", got)
			}
		})
	}
}

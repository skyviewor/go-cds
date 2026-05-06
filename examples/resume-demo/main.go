package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	cds "github.com/skyviewor/go-cds"
)

func main() {
	payload := []byte("abcdefghijklmnopqrstuvwxyz0123456789")
	var firstRequest atomic.Bool
	firstRequest.Store(true)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))

			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}

			if firstRequest.Load() {
				firstRequest.Store(false)
				hj, ok := w.(http.Hijacker)
				if !ok {
					http.Error(w, "hijacking not supported", http.StatusInternalServerError)
					return
				}
				conn, buf, err := hj.Hijack()
				if err != nil {
					log.Printf("hijack failed: %v", err)
					return
				}
				defer conn.Close()

				_, _ = buf.WriteString("HTTP/1.1 200 OK\r\n")
				_, _ = buf.WriteString("Content-Type: application/octet-stream\r\n")
				_, _ = buf.WriteString(fmt.Sprintf("Content-Length: %d\r\n", len(payload)))
				_, _ = buf.WriteString("\r\n")
				_, _ = buf.Write(payload[:10])
				_ = buf.Flush()

				if tcpConn, ok := conn.(*net.TCPConn); ok {
					_ = tcpConn.SetLinger(0)
				}
				return
			}

			if got := r.Header.Get("Range"); got != "bytes=10-" {
				http.Error(w, "expected Range bytes=10-", http.StatusRequestedRangeNotSatisfiable)
				return
			}

			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[10:])
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := cds.NewClient(
		cds.WithAPIKey("local-demo-token"),
		cds.WithRetryMax(3),
		cds.WithSleepMax(500*time.Millisecond),
		cds.WithTimeout(10*time.Second),
	)
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.Remote(context.Background(), server.URL+"/file")
	if err != nil {
		log.Fatal(err)
	}

	target := filepath.Join(os.TempDir(), "go-cds-resume-demo.bin")
	fmt.Printf("target=%s\n", target)

	path, err := result.Download(context.Background(), target)
	if err != nil {
		log.Fatal(err)
	}

	downloaded, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("downloaded_bytes=%d\n", len(downloaded))
	fmt.Printf("content_match=%t\n", string(downloaded) == string(payload))
	fmt.Println("If you saw 'resuming download at byte 10' in the logs, resume was triggered successfully.")
}

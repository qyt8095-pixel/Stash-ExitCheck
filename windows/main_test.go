package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestRouting(t *testing.T) {
	bin := os.Getenv("TEST_CORE")
	if bin == "" {
		t.Skip()
	}
	var nodes []M
	for i := 0; i < 2; i++ {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, rw, _ := w.(http.Hijacker).Hijack()
			defer conn.Close()
			fmt.Fprint(conn, "HTTP/1.1 200 OK\r\n\r\n")
			http.ReadRequest(rw.Reader)
			fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nConnection: close\r\n\r\n%d", i)
		}))
		defer srv.Close()
		nodes = append(nodes, M{"name": fmt.Sprint("exit", i), "type": "http", "server": "127.0.0.1", "port": srv.Listener.Addr().(*net.TCPAddr).Port})
	}
	a, stop, ok := startCore(context.Background(), bin, nodes)
	if !ok {
		t.Fatal("startup")
	}
	defer stop()
	for i, x := range a {
		u, _ := url.Parse("http://" + x)
		c := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}, Timeout: 3 * time.Second}
		r, e := c.Get("http://example.invalid/")
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if string(b) != fmt.Sprint(i) {
			t.Fatalf("wrong route %v %q", r.Status, string(b))
		}
	}
}

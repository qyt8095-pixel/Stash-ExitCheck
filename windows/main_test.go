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
	"os/exec"
	"strings"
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

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDiagnosis(t *testing.T) {
	for _, name := range []string{"🌐 官网：Mizuku.net", "剩余流量：39 GB", "套餐还有 26 天到期", "防失联(官网与支付)"} {
		if !announcement(name) {
			t.Fatal(name)
		}
	}
	if announcement("US·ISP·Charter") || announcement("US·MIO") {
		t.Fatal("valid node hidden")
	}
	attempts := 0
	client := &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
		code := 200
		body := ""
		switch r.URL.Host {
		case "my.ippure.com":
			attempts++
			code = 429
		case "www.gstatic.com":
			code = 204
		case "api.ipapi.is":
			body = `{"ip":"192.0.2.1","is_datacenter":false}`
		default:
			t.Fatal(r.URL.Host)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	r := diagnose(context.Background(), client, "US·MIO", options{true, true, 10, 3})
	if !r.Retry || r.Score != nil || r.Kind != "非机房" || attempts != 1 || !strings.Contains(r.Extra, "连通测试通过") || !strings.Contains(r.Extra, "429") {
		t.Fatal(r)
	}
	attempts = 0
	client.Transport = fakeTransport(func(*http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return nil, io.EOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ip":"192.0.2.1","fraudScore":0,"isResidential":true}`))}, nil
	})
	r = diagnose(context.Background(), client, "test", options{retries: 1})
	if attempts != 2 || r.Score == nil || *r.Score != 0 || r.Retry || r.Kind != "住宅" {
		t.Fatal(r)
	}
}

func TestCoreSummary(t *testing.T) {
	var d diagnosticLog
	fmt.Fprint(&d, "[TCP] dial exit1 127.0.0.1:3000 --> test error: secret.host:123 dial tcp: connection ref")
	fmt.Fprint(&d, "used\n[TCP] dial exit2 local --> test error: lookup failed resolve error\n")
	if d.reason("exit1") != "连接被拒绝" || d.reason("exit2") != "节点域名解析异常" || d.reason("exit3") != "" {
		t.Fatal(d.kinds)
	}
}
func TestAnonymousResponse(t *testing.T) {
	client := &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
		code := 403
		if r.URL.Host == "api.ipapi.is" {
			code = 200
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"ip":"192.0.2.55","country":"France","city":"Paris","asn":"AS123 Test"}`))}, nil
	})}
	r := diagnose(context.Background(), client, "sample", options{dual: true})
	if r.Score != nil || r.Kind != "未知" || r.Location != "France Paris" || r.ISP != "AS123 Test" || !strings.Contains(r.Extra, "未提供检测标签") {
		t.Fatal(r)
	}
}

func TestExactChain(t *testing.T) {
	data := `{"connections":[{"metadata":{"sourceIP":"127.0.0.1","sourcePort":"2345","host":"my.ippure.com"},"chains":["other"]},{"metadata":{"sourceIP":"127.0.0.1","sourcePort":3456,"host":"my.ippure.com"},"chains":["MIO","select"]}]}`
	if findChain(strings.NewReader(data), "3456") != "MIO ← select" || findChain(strings.NewReader(data), "12") != "" {
		t.Fatal("source port mismatch")
	}
	m := M{}
	networkProfile{DNS: M{"enable": true, "listen": "0.0.0.0:53", "nameserver": []string{"system"}, "proxy-server-nameserver": []string{"system"}}}.apply(m)
	if m["dns"].(M)["listen"] != nil || m["dns"].(M)["proxy-server-nameserver"] == nil {
		t.Fatal("resolver options")
	}
}

func TestLiveChain(t *testing.T) {
	bin := os.Getenv("TEST_CORE")
	if bin == "" {
		t.Skip()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _, _ := w.(http.Hijacker).Hijack()
		defer c.Close()
		fmt.Fprint(c, "HTTP/1.1 200 OK\r\n\r\n")
		c.SetDeadline(time.Now().Add(4 * time.Second))
		io.Copy(io.Discard, c)
	}))
	defer srv.Close()
	ctl, addr := port(), port()
	_, n, _ := net.SplitHostPort(addr)
	config := fmt.Sprintf("mixed-port: %s\nexternal-controller: %s\nproxies:\n - {type: http, name: MIO, server: 127.0.0.1, port: %d}\nrules: [\"MATCH,MIO\"]\n", n, ctl, srv.Listener.Addr().(*net.TCPAddr).Port)
	cmd := exec.Command(bin, "-d", t.TempDir(), "-f", "-")
	cmd.Stdin = strings.NewReader(config)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	var c net.Conn
	for i := 0; i < 50; i++ {
		c, _ = net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if c != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if c == nil {
		t.Fatal("no listener")
	}
	defer c.Close()
	fmt.Fprint(c, "CONNECT my.ippure.com:443 HTTP/1.1\r\nHost: my.ippure.com:443\r\n\r\n")
	c.SetDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 256)
	if _, e := c.Read(buf); e != nil {
		t.Fatal(e)
	}
	fmt.Fprint(c, "mock")
	_, src, _ := net.SplitHostPort(c.LocalAddr().String())
	for i := 0; i < 10; i++ {
		time.Sleep(50 * time.Millisecond)
		if queryChain(context.Background(), src, func(ctx context.Context, _, _ string) (net.Conn, error) {
			return net.DialTimeout("tcp", ctl, time.Second)
		}) == "MIO" {
			return
		}
	}
	t.Fatal("no matching route")
}

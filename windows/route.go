package main

import (
	"context"
	"encoding/json"
	"fmt"
	"gopkg.in/yaml.v3"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"strings"
	"time"
)

type routeKey struct{}
type profileKey struct{}
type networkProfile struct {
	IPv6        *bool  `yaml:"ipv6"`
	Hosts       M      `yaml:"hosts"`
	DNS         M      `yaml:"dns"`
	Fingerprint string `yaml:"global-client-fingerprint"`
}

func profile(path string) networkProfile {
	var p networkProfile
	b, e := os.ReadFile(path)
	if e == nil && yaml.Unmarshal(b, &p) == nil {
		return p
	}
	return networkProfile{}
}

// Only carry resolver options. Never inherit TUN, DNS listener, proxy ports, or controllers.
func (p networkProfile) apply(m M) {
	if p.IPv6 != nil {
		m["ipv6"] = *p.IPv6
	}
	if len(p.Hosts) > 0 {
		m["hosts"] = p.Hosts
	}
	if p.Fingerprint != "" {
		m["global-client-fingerprint"] = p.Fingerprint
	}
	if p.DNS["enable"] != true {
		return
	}
	dns := M{"enable": true, "enhanced-mode": "redir-host"}
	for _, k := range []string{"ipv6", "use-hosts", "use-system-hosts", "default-nameserver", "proxy-server-nameserver", "nameserver"} {
		if v, ok := p.DNS[k]; ok {
			dns[k] = v
		}
	}
	if dns["nameserver"] != nil {
		m["dns"] = dns
	}
}
func findChain(r io.Reader, port string) string {
	var list struct {
		Connections []struct {
			Metadata struct {
				Host, SourceIP string
				SourcePort     any
			}
			Chains []string
		}
	}
	if json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&list) != nil {
		return ""
	}
	for _, c := range list.Connections {
		m := c.Metadata
		if strings.EqualFold(m.Host, "my.ippure.com") && net.ParseIP(m.SourceIP).IsLoopback() && fmt.Sprint(m.SourcePort) == port && len(c.Chains) > 0 {
			return strings.Join(c.Chains, " ← ")
		}
	}
	return ""
}
func queryChain(ctx context.Context, port string, dial func(context.Context, string, string) (net.Conn, error)) string {
	tr := &http.Transport{DialContext: dial, DisableKeepAlives: true}
	cli := http.Client{Transport: tr, Timeout: 1200 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost/connections", nil)
	res, err := cli.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ""
	}
	return findChain(res.Body, port)
}

// Query while the IPPure tunnel is open, before sending the HTTPS request.
func traceRequest(ctx context.Context, req *http.Request) *http.Request {
	dst, ok := ctx.Value(routeKey{}).(*string)
	if !ok || req.URL.Host != "my.ippure.com" {
		return req
	}
	return req.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		_, p, e := net.SplitHostPort(info.Conn.LocalAddr().String())
		if e == nil {
			*dst = queryChain(ctx, p, pipeDial)
		}
	}}))
}

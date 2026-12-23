package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"gopkg.in/yaml.v3"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page string

type M = map[string]any
type Config struct {
	Nodes   []M `yaml:"proxies"`
	Sources map[string]struct {
		Path, URL string
		Payload   []M
	} `yaml:"proxy-providers"`
}

func load(path string) (nodes []M, miss int) {
	var cfg Config
	b, err := os.ReadFile(path)
	if err != nil || yaml.Unmarshal(b, &cfg) != nil {
		return nil, 1
	}
	nodes = cfg.Nodes
	for _, s := range cfg.Sources {
		if len(s.Payload) > 0 {
			nodes = append(nodes, s.Payload...)
			continue
		}
		p := s.Path
		if p == "" && s.URL != "" {
			p = fmt.Sprintf("proxies/%x", md5.Sum([]byte(s.URL)))
		}
		if p == "" {
			miss++
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(path), p)
		}
		var part Config
		raw, e := os.ReadFile(p)
		if e != nil || yaml.Unmarshal(raw, &part) != nil || len(part.Nodes) == 0 {
			miss++
			continue
		}
		nodes = append(nodes, part.Nodes...)
	}
	return
}
func find(paths ...string) string {
	for _, p := range paths {
		if f, e := os.Stat(p); e == nil && f.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
func locate() (string, string) {
	dir := filepath.Join(os.Getenv("APPDATA"), "io.github.clash-verge-rev.clash-verge-rev")
	cfg := find(filepath.Join(dir, "clash-verge.yaml"))
	base := filepath.Join(os.Getenv("ProgramFiles"), "Clash Verge")
	core := find(filepath.Join(base, "verge-mihomo.exe"), filepath.Join(base, "verge-mihomo-alpha.exe"))
	if runtime.GOOS == "windows" {
		ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		b, _ := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-Process -Name verge-mihomo,verge-mihomo-alpha -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Path").Output()
		if p := find(strings.TrimSpace(string(b))); p != "" {
			core = p
		}
		if cfg == "" {
			cfg = find(filepath.Join(filepath.Dir(core), ".config", filepath.Base(dir), "clash-verge.yaml"))
		}
	}
	for _, a := range os.Args[1:] {
		if strings.HasSuffix(strings.ToLower(a), ".yaml") || strings.HasSuffix(strings.ToLower(a), ".yml") {
			cfg = find(a)
		} else {
			core = find(a)
		}
	}
	return core, cfg
}
func port() string {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return ""
	}
	defer l.Close()
	return l.Addr().String()
}

type Row struct {
	Name, IP, Kind, Origin, Location, ISP, Extra, Error string
	Score                                               *int
	Ms                                                  int64
}
type Info struct {
	IP, Country, City, AsOrganization string
	Asn                               any
	FraudScore                        *int
	IsResidential, IsBroadcast        *bool
	DC                                *bool `json:"is_datacenter"`
	VPN                               *bool `json:"is_vpn"`
	Abuse                             *bool `json:"is_abuser"`
}

func get(ctx context.Context, c *http.Client, link string) (d Info, msg string) {
	req, _ := http.NewRequestWithContext(ctx, "GET", link, nil)
	resp, e := c.Do(req)
	if e != nil {
		return d, "连接失败或超时"
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return d, fmt.Sprint("HTTP ", resp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 100000)).Decode(&d) != nil || net.ParseIP(d.IP) == nil {
		return d, "无有效 IP"
	}
	return
}
func tag(flag *bool, a, b string) string {
	if flag == nil {
		return "未知"
	}
	if *flag {
		return a
	}
	return b
}
func probe(ctx context.Context, addr, name string, extra bool) Row {
	r := Row{Name: name}
	u, _ := url.Parse("http://" + addr)
	tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	c := &http.Client{Timeout: 10 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	d, e := get(ctx, c, "https://my.ippure.com/v1/info")
	r.Ms = time.Since(start).Milliseconds()
	if e != "" {
		r.Error = e
		return r
	}
	r.IP = d.IP
	r.Kind = tag(d.IsResidential, "住宅", "机房")
	r.Origin = tag(d.IsBroadcast, "广播", "原生")
	if d.FraudScore != nil && *d.FraudScore >= 0 && *d.FraudScore <= 100 {
		r.Score = d.FraudScore
	}
	r.Location = strings.TrimSpace(d.Country + " " + d.City)
	r.ISP = d.AsOrganization
	if d.Asn != nil {
		r.ISP = fmt.Sprint("AS", d.Asn, " ", r.ISP)
	}
	if extra {
		v, err := get(ctx, c, "https://api.ipapi.is/")
		if err != "" {
			r.Extra = err
		} else if !net.ParseIP(v.IP).Equal(net.ParseIP(r.IP)) {
			r.Extra = "出口不同 " + v.IP
		} else {
			r.Extra = tag(v.DC, "机房", "非机房") + " / VPN " + tag(v.VPN, "是", "否") + " / 滥用 " + tag(v.Abuse, "是", "否")
		}
	}
	return r
}
func startCore(ctx context.Context, bin string, nodes []M) ([]string, func(), bool) {
	var ls []M
	var addrs []string
	used := map[string]bool{}
	for i, n := range nodes {
		a := port()
		if a == "" || used[a] {
			return nil, nil, false
		}
		used[a] = true
		addrs = append(addrs, a)
		_, s, _ := net.SplitHostPort(a)
		var p int
		fmt.Sscan(s, &p)
		ls = append(ls, M{"name": fmt.Sprint("in", i), "type": "http", "listen": "127.0.0.1", "port": p, "proxy": n["name"]})
	}
	dir, err := os.MkdirTemp("", "exitcheck-")
	if err != nil {
		return nil, nil, false
	}
	data, _ := json.Marshal(M{"listeners": ls, "proxies": nodes, "rules": []string{"MATCH,REJECT"}, "log-level": "silent", "ipv6": true})
	cmd := exec.CommandContext(ctx, bin, "-d", dir, "-f", "-")
	cmd.Stdin = bytes.NewReader(data)
	prepare(cmd)
	if cmd.Start() != nil {
		os.RemoveAll(dir)
		return nil, nil, false
	}
	release := attach(cmd)
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	stop := func() { release(); cmd.Process.Kill(); <-done; os.RemoveAll(dir) }
	for i := 0; i < 100; i++ {
		select {
		case <-done:
			stop()
			return nil, nil, false
		case <-time.After(50 * time.Millisecond):
		}
		c, err := net.DialTimeout("tcp", addrs[len(addrs)-1], 80*time.Millisecond)
		if err == nil {
			c.Close()
			return addrs, stop, true
		}
	}
	stop()
	return nil, nil, false
}
func scan(ctx context.Context, bin string, nodes []M, extra bool, send func(Row)) {
	if ctx.Err() != nil || len(nodes) == 0 {
		return
	}
	addrs, stop, ok := startCore(ctx, bin, nodes)
	if !ok {
		if len(nodes) == 1 {
			send(Row{Name: fmt.Sprint(nodes[0]["name"]), Error: "内核启动失败或节点格式不兼容"})
			return
		}
		h := len(nodes) / 2
		scan(ctx, bin, nodes[:h], extra, send)
		scan(ctx, bin, nodes[h:], extra, send)
		return
	}
	defer stop()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	for i, n := range nodes {
		sem <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			send(probe(ctx, addrs[i], fmt.Sprint(n["name"]), extra))
			time.Sleep(350 * time.Millisecond)
		}()
	}
	wg.Wait()
}
func main() {
	bin, path := locate()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	key := rand.Text()
	host := l.Addr().String()
	link := "http://" + host + "/#" + key
	fmt.Println("ExitCheck | Keep this window open. Close it to quit.\n", link)
	var lock sync.Mutex
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		if r.Host != host {
			w.WriteHeader(403)
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
			return
		}
		if r.Method != "POST" || r.Header.Get("X-Session") != key || r.Header.Get("Origin") != "http://"+host {
			w.WriteHeader(403)
			return
		}
		if !lock.TryLock() {
			w.WriteHeader(409)
			return
		}
		defer lock.Unlock()
		raw, miss := load(path)
		var nodes []M
		var skip []Row
		for _, v := range raw {
			name, _ := v["name"].(string)
			t, _ := v["type"].(string)
			if name == "" || t == "" || t == "direct" || t == "reject" || t == "dns" || t == "pass" || v["dialer-proxy"] != nil || v["command"] != nil {
				skip = append(skip, Row{Name: name, Error: "内置策略、链式或不支持的配置"})
				continue
			}
			v["name"] = fmt.Sprint("exit", len(nodes))
			v["_display"] = name
			nodes = append(nodes, v)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		var mu sync.Mutex
		emit := func(x any) { mu.Lock(); defer mu.Unlock(); enc.Encode(x); w.(http.Flusher).Flush() }
		emit(M{"Total": len(raw), "Miss": miss, "Core": bin != "", "Config": path != ""})
		if r.URL.Path != "/run" || bin == "" {
			return
		}
		for _, s := range skip {
			emit(s)
		}
		names := map[string]string{}
		for _, v := range nodes {
			names[v["name"].(string)] = v["_display"].(string)
			delete(v, "_display")
		}
		for i := 0; i < len(nodes) && r.Context().Err() == nil; i += 24 {
			scan(r.Context(), bin, nodes[i:min(i+24, len(nodes))], r.URL.Query().Get("dual") == "1", func(s Row) { s.Name = names[s.Name]; emit(s) })
		}
	})
	if runtime.GOOS == "windows" {
		exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), link).Start()
	}
	(&http.Server{ReadHeaderTimeout: 5 * time.Second}).Serve(l)
}

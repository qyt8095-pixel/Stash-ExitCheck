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
	"regexp"
	"runtime"
	"strconv"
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
	Chain                                               string
	ID                                                  string
	Retry                                               bool
	Name, IP, Kind, Origin, Location, ISP, Extra, Error string
	Score                                               *int
	Ms                                                  int64
}
type Info struct {
	IP, Country, City, AsOrganization string
	Company                           any
	Asn                               any
	FraudScore                        *int
	IsResidential, IsBroadcast        *bool
	DC                                *bool `json:"is_datacenter"`
	VPN                               *bool `json:"is_vpn"`
	Abuse                             *bool `json:"is_abuser"`
}

func get(ctx context.Context, c *http.Client, link string) (d Info, msg string) {
	req, _ := http.NewRequestWithContext(ctx, "GET", link, nil)
	resp, e := c.Do(traceRequest(ctx, req))
	if e != nil {
		return d, shortError(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return d, fmt.Sprint("HTTP ", resp.StatusCode)
	}
	if e := json.NewDecoder(io.LimitReader(resp.Body, 100000)).Decode(&d); e != nil {
		return d, "响应读取失败 · " + shortError(e)
	}
	if net.ParseIP(d.IP) == nil {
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

var notice = regexp.MustCompile(`^(官网[：:]|剩余流量|套餐还有|防失联|距离下次重置|到期时间|订阅到期|流量重置)`)

func announcement(name string) bool {
	return notice.MatchString(strings.TrimLeftFunc(name, func(r rune) bool {
		return r == ' ' || r == '🌐' || r == '📢' || r == '📣' || r == '📅' || r == '⏳' || r == '⚠' || r == '️'
	}))
}

type options struct {
	dual, health     bool
	timeout, retries int
}

func shortError(e error) string {
	s := strings.ToLower(e.Error())
	switch {
	case strings.Contains(s, "no such host") || strings.Contains(s, "lookup ") || strings.Contains(s, "dns"):
		return "DNS 解析失败"
	case strings.Contains(s, "certificate") || strings.Contains(s, "x509"):
		return "TLS 证书异常"
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline exceeded"):
		return "请求超时"
	case strings.Contains(s, "tls"):
		return "TLS 握手失败"
	case strings.Contains(s, "refused"):
		return "连接被拒绝"
	case strings.Contains(s, "eof") || strings.Contains(s, "reset") || strings.Contains(s, "closed"):
		return "连接提前断开"
	case strings.Contains(s, "proxyconnect") || strings.Contains(s, "bad gateway"):
		return "代理隧道失败"
	case strings.Contains(s, "cancel"):
		return "已停止"
	default:
		return "请求或响应异常"
	}
}
func health(ctx context.Context, c *http.Client) string {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.gstatic.com/generate_204", nil)
	res, e := c.Do(req)
	if e != nil {
		return "连通测试 " + shortError(e)
	}
	defer res.Body.Close()
	if res.StatusCode == 204 {
		return "连通测试通过"
	}
	return fmt.Sprint("连通测试 HTTP ", res.StatusCode)
}
func probe(ctx context.Context, addr, name string, opt options) Row {
	u, _ := url.Parse("http://" + addr)
	tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	c := &http.Client{Timeout: time.Duration(opt.timeout) * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return diagnose(ctx, c, name, opt)
}
func diagnose(ctx context.Context, c *http.Client, name string, opt options) (r Row) {
	r.Name = name
	start := time.Now()
	defer func() { r.Ms = time.Since(start).Milliseconds() }()
	var d Info
	var e string
	var notes []string
	for i := 0; i <= opt.retries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				r.Error = "已停止"
				return
			case <-time.After(time.Duration(i) * 500 * time.Millisecond):
			}
		}
		d, e = get(ctx, c, "https://my.ippure.com/v1/info")
		if e == "" {
			if i > 0 {
				notes = append(notes, fmt.Sprintf("重试 %d 次成功", i))
			}
			break
		}
		if strings.HasPrefix(e, "HTTP 4") || ctx.Err() != nil {
			break
		}
	}
	if e != "" {
		r.Retry = true
		notes = append(notes, "IPPure "+e)
		if opt.health && ctx.Err() == nil {
			notes = append(notes, health(ctx, c))
		}
	} else {
		r.IP = d.IP
		r.Kind = tag(d.IsResidential, "住宅", "机房")
		r.Origin = tag(d.IsBroadcast, "广播", "原生")
		if d.FraudScore != nil && *d.FraudScore >= 0 && *d.FraudScore <= 100 {
			r.Score = d.FraudScore
		} else {
			r.Retry = true
			notes = append(notes, "IPPure 未评分")
		}
		r.Location = strings.TrimSpace(d.Country + " " + d.City)
		r.ISP = d.AsOrganization
		if d.Asn != nil {
			r.ISP = fmt.Sprint("AS", d.Asn, " ", r.ISP)
		}
	}
	if opt.dual && ctx.Err() == nil {
		v, err := get(ctx, c, "https://api.ipapi.is/")
		if err != "" {
			notes = append(notes, "ipapi.is "+err)
		} else if r.IP != "" && !net.ParseIP(v.IP).Equal(net.ParseIP(r.IP)) {
			notes = append(notes, "备用出口不同 "+v.IP)
		} else {
			if r.IP == "" {
				r.IP = v.IP
				r.Location = strings.TrimSpace(v.Country + " " + v.City)
				if a, ok := v.Asn.(string); ok {
					r.ISP = a
				}
				if a, ok := v.Company.(string); ok && r.ISP == "" {
					r.ISP = a
				}
				r.Kind = tag(v.DC, "机房", "非机房")
				r.Origin = "未知"
				notes = append(notes, "备用 IP · 未评分")
			}
			if v.DC == nil && v.VPN == nil && v.Abuse == nil {
				notes = append(notes, "ipapi.is 未提供检测标签")
			} else {
				notes = append(notes, "ipapi.is "+tag(v.DC, "机房", "非机房")+" / VPN "+tag(v.VPN, "是", "否")+" / 滥用 "+tag(v.Abuse, "是", "否"))
			}
		}
	}
	r.Extra = strings.Join(notes, " · ")
	if r.IP == "" {
		r.Error = r.Extra
	}
	return
}

// Keep only an error category per generated node ID. Never display or save raw core logs.
type diagnosticLog struct {
	mu      sync.Mutex
	pending string
	kinds   map[string]string
}

var dialFailure = regexp.MustCompile(`\[TCP\] dial (exit[0-9]+) .*?error: (.*)`)

func (d *diagnosticLog) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pending += string(b)
	for {
		line, rest, ok := strings.Cut(d.pending, "\n")
		if !ok {
			if len(d.pending) > 16384 {
				d.pending = ""
			}
			break
		}
		d.pending = rest
		m := dialFailure.FindStringSubmatch(line)
		if len(m) == 0 {
			continue
		}
		msg := strings.ToLower(m[2])
		kind := shortError(fmt.Errorf("%s", msg))
		switch {
		case strings.Contains(msg, "resolve") || strings.Contains(msg, "no ip address"):
			kind = "节点域名解析异常"
		case strings.Contains(msg, "authentication failed") || strings.Contains(msg, "unauthorized") || strings.Contains(msg, "invalid password"):
			kind = "上游认证失败"
		case strings.Contains(msg, "unreachable") || strings.Contains(msg, "no route"):
			kind = "网络不可达"
		case strings.Contains(msg, "actively refused"):
			kind = "连接被拒绝"
		case kind == "请求或响应异常":
			kind = "出站拨号失败"
		}
		if d.kinds == nil {
			d.kinds = map[string]string{}
		}
		d.kinds[m[1]] = kind
	}
	return len(b), nil
}
func (d *diagnosticLog) reason(name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.kinds[name]
}
func currentPort(path string) int {
	var v struct {
		Mixed int `yaml:"mixed-port"`
		HTTP  int `yaml:"port"`
	}
	b, e := os.ReadFile(path)
	if e != nil || yaml.Unmarshal(b, &v) != nil {
		return 0
	}
	for _, n := range []int{v.Mixed, v.HTTP} {
		if n > 0 && n <= 65535 {
			return n
		}
	}
	return 0
}
func startCore(ctx context.Context, bin string, nodes []M, logs ...*diagnosticLog) ([]string, func(), bool) {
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
	settings := M{"listeners": ls, "proxies": nodes, "rules": []string{"MATCH,REJECT"}, "log-level": "warning", "ipv6": true, "tcp-concurrent": true}
	if p, ok := ctx.Value(profileKey{}).(networkProfile); ok {
		p.apply(settings)
	}
	data, _ := json.Marshal(settings)
	cmd := exec.CommandContext(ctx, bin, "-d", dir, "-f", "-")
	cmd.Stdin = bytes.NewReader(data)
	prepare(cmd)
	if len(logs) > 0 {
		cmd.Stdout = logs[0]
		cmd.Stderr = logs[0]
	}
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
func scan(ctx context.Context, bin string, nodes []M, extra options, send func(Row)) {
	if ctx.Err() != nil || len(nodes) == 0 {
		return
	}
	logs := new(diagnosticLog)
	addrs, stop, ok := startCore(ctx, bin, nodes, logs)
	if !ok {
		if len(nodes) == 1 {
			send(Row{Name: fmt.Sprint(nodes[0]["name"]), Retry: true, Error: "内核启动失败或节点格式不兼容"})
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
			row := probe(ctx, addrs[i], fmt.Sprint(n["name"]), extra)
			if reason := logs.reason(row.Name); reason != "" && row.Retry {
				row.Extra += " · 内核记录 " + reason
				if row.Error != "" {
					row.Error = row.Extra
				}
			}
			send(row)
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
		q := r.URL.Query()
		seconds, _ := strconv.Atoi(q.Get("timeout"))
		if seconds < 5 || seconds > 60 {
			seconds = 15
		}
		retries, _ := strconv.Atoi(q.Get("retry"))
		if retries < 0 || retries > 3 {
			retries = 1
		}
		opt := options{q.Get("dual") == "1", q.Get("health") == "1", seconds, retries}
		if r.URL.Path == "/current" {
			port := currentPort(path)
			w.Header().Set("Content-Type", "application/json")
			if port == 0 {
				json.NewEncoder(w).Encode(Row{Error: "未找到当前配置的 mixed-port 或 port"})
				return
			}
			opt.retries = 0
			var chain string
			ctx := context.WithValue(r.Context(), routeKey{}, &chain)
			row := probe(ctx, fmt.Sprintf("127.0.0.1:%d", port), "Clash 当前分流", opt)
			row.Chain = chain
			json.NewEncoder(w).Encode(row)
			return
		}
		var picked []string
		if r.URL.Path == "/run" && r.ContentLength != 0 {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&picked) != nil {
				w.WriteHeader(400)
				return
			}
		}
		ids := map[string]bool{}
		for _, id := range picked {
			ids[id] = true
		}
		var list []M
		hidden := 0
		counts := map[string]int{}

		var nodes []M
		var skip []Row
		for _, v := range raw {
			name, _ := v["name"].(string)
			if announcement(name) && q.Get("notice") != "1" {
				hidden++
				continue
			}
			counts[name]++
			id := fmt.Sprint(counts[name], "/", name)
			list = append(list, M{"ID": id, "Name": name})
			if len(ids) > 0 && !ids[id] {
				continue
			}
			t, _ := v["type"].(string)
			if name == "" || t == "" || t == "direct" || t == "reject" || t == "dns" || t == "pass" || v["dialer-proxy"] != nil || v["command"] != nil {
				skip = append(skip, Row{ID: id, Name: name, Error: "内置策略、链式或不支持的配置"})
				continue
			}
			v["name"] = fmt.Sprint("exit", len(nodes))
			v["_display"] = name
			v["_id"] = id
			nodes = append(nodes, v)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		var mu sync.Mutex
		emit := func(x any) { mu.Lock(); defer mu.Unlock(); enc.Encode(x); w.(http.Flusher).Flush() }
		emit(M{"Total": len(list), "List": list, "Hidden": hidden, "Count": len(nodes) + len(skip), "Miss": miss, "Core": bin != "", "Config": path != ""})
		if r.URL.Path != "/run" || bin == "" {
			return
		}
		for _, s := range skip {
			emit(s)
		}
		names := map[string]string{}
		identity := map[string]string{}
		for _, v := range nodes {
			names[v["name"].(string)] = v["_display"].(string)
			identity[v["name"].(string)] = v["_id"].(string)
			delete(v, "_id")
			delete(v, "_display")
		}
		ctx := r.Context()
		if q.Get("inherit") == "1" {
			ctx = context.WithValue(ctx, profileKey{}, profile(path))
		}
		for i := 0; i < len(nodes) && r.Context().Err() == nil; i += 24 {
			scan(ctx, bin, nodes[i:min(i+24, len(nodes))], opt, func(s Row) { s.ID = identity[s.Name]; s.Name = names[s.Name]; emit(s) })
		}
	})
	if runtime.GOOS == "windows" {
		exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), link).Start()
	}
	(&http.Server{ReadHeaderTimeout: 5 * time.Second}).Serve(l)
}

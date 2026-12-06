// 本地 Agent：在 127.0.0.1:7891 提供 HTTP 代理，每个连接经 TLS 隧道交给 VPS 上的 caibao-relay。
//
//   - CONNECT host:port（HTTPS、wss）和绝对 URI 的 http 请求都走 relay，不在本地解析域名
//   - 127.0.0.1:53 上的本地 DNS 也经 relay 转发（见 dns.go）
//   - 代理要求 Basic 认证（用户名 caibao，口令见 caibao.json），防止本机其他程序借用
//   - /__caibao/health、/__caibao/stop 是控制接口，要带 X-Caibao-Control 头
//   - 后台常驻，从 caibao-agent.exe 运行，不占用 caibao.exe/caibaorun.exe，重新编译可以直接覆盖
//   - relay 连不上时返回 502，不退回 Clash 或直连
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	agentExe      = "caibao-agent" + exeSuffix
	controlPrefix = "/__caibao/"
	relayTimeout  = 10 * time.Second
)

// 给子进程用的代理地址（带本地口令）
func localProxyURL() string {
	return "http://caibao:" + cfg.LocalPass + "@" + proxyAddr
}

type agent struct {
	started time.Time
	stop    chan struct{}
	once    sync.Once
	active  atomic.Int64
	total   atomic.Int64
	failed  atomic.Int64
	logMu   sync.Mutex
	log     *os.File
}

// caibao __agent：前台运行 Agent（由 startAgent 后台拉起，macOS 上也由 launchd 拉起）。
// 收到 SIGTERM/Ctrl+C 时正常退出（退出码 0），launchd 不会再拉起。
func runAgent() int {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	ext := make(chan struct{})
	go func() { <-sigs; close(ext) }()
	return serveAgent(ext)
}

// 运行 Agent，直到控制接口要求停止，或 ext 被关闭（服务停止/收到信号）
func serveAgent(ext <-chan struct{}) int {
	ln, err := net.Listen("tcp", proxyAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "caibao agent: 监听 %s 失败（已有 Agent 在运行？）：%v\n", proxyAddr, err)
		return 1
	}
	a := &agent{started: time.Now(), stop: make(chan struct{})}
	p := filepath.Join(dir, "agent.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 5<<20 {
		os.Rename(p, p+".old")
	}
	a.log, _ = os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	a.logf("Agent 启动 pid=%d，relay=%s", os.Getpid(), cfg.Relay)
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 30 * time.Second}
	go srv.Serve(ln)
	a.startDNS()
	select {
	case <-a.stop:
		a.logf("Agent 停止（控制接口请求）")
	case <-ext:
		a.logf("Agent 停止（服务停止或收到信号）")
	}
	srv.Close()
	return 0
}

func (a *agent) logf(format string, args ...any) {
	if a.log == nil {
		return
	}
	a.logMu.Lock()
	fmt.Fprintf(a.log, time.Now().Format("2006-01-02 15:04:05.000")+" "+format+"\n", args...)
	a.logMu.Unlock()
}

func (a *agent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect && !r.URL.IsAbs() {
		a.control(w, r)
		return
	}
	if !proxyAuthorized(r) {
		w.Header().Set("Proxy-Authenticate", `Basic realm="caibao"`)
		http.Error(w, "caibao: 需要代理认证", http.StatusProxyAuthRequired)
		return
	}
	target := r.Host
	if r.Method != http.MethodConnect {
		target = r.URL.Host
		if r.URL.Port() == "" {
			target = net.JoinHostPort(r.URL.Hostname(), "80")
		}
	}
	a.total.Add(1)
	a.active.Add(1)
	defer a.active.Add(-1)
	t0 := time.Now()
	up, err := dialRelay(target)
	if err != nil && !strings.HasPrefix(err.Error(), "relay：") {
		// 握手被断开这类偶发错误重试一次；relay 明确拒绝（ERR）的不重试
		a.logf("%s 第一次失败，重试：%v", target, err)
		up, err = dialRelay(target)
	}
	if err != nil {
		a.failed.Add(1)
		a.logf("%s 失败（%v）：%v", target, time.Since(t0).Round(time.Millisecond), err)
		http.Error(w, "caibao relay: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer up.Close()

	if r.Method != http.MethodConnect {
		// 普通 http：改成相对路径转给目标，读完请求体后再接管连接
		r.Header.Del("Proxy-Authorization")
		r.Header.Del("Proxy-Connection")
		r.Header.Set("Connection", "close")
		r.RequestURI = ""
		r.URL.Scheme, r.URL.Host = "", ""
		if err := r.Write(up); err != nil {
			http.Error(w, "caibao relay: "+err.Error(), http.StatusBadGateway)
			return
		}
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "caibao: 不支持接管连接", http.StatusInternalServerError)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	if r.Method == http.MethodConnect {
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
	}
	sent, recv := spliceConn(conn, brw.Reader, up)
	a.logf("%s 上行 %d 下行 %d 用时 %v", target, sent, recv, time.Since(t0).Round(time.Millisecond))
}

func proxyAuthorized(r *http.Request) bool {
	h := r.Header.Get("Proxy-Authorization")
	enc, ok := strings.CutPrefix(h, "Basic ")
	if !ok {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(b, []byte("caibao:"+cfg.LocalPass)) == 1
}

func (a *agent) control(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Caibao-Control")), []byte(cfg.ControlToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case controlPrefix + "health":
		json.NewEncoder(w).Encode(map[string]any{
			"pid": os.Getpid(), "started": a.started.Format(time.RFC3339),
			"active": a.active.Load(), "total": a.total.Load(), "failed": a.failed.Load(),
		})
	case controlPrefix + "stop":
		io.WriteString(w, "ok\n")
		a.once.Do(func() { go func() { time.Sleep(100 * time.Millisecond); close(a.stop) }() })
	default:
		http.NotFound(w, r)
	}
}

// 连 relay：TLS 1.3，按指纹校验自签证书，发首行，等 OK
func dialRelay(target string) (net.Conn, error) {
	d := &net.Dialer{Timeout: relayTimeout, KeepAlive: 30 * time.Second}
	conf := &tls.Config{
		ServerName:         "caibao-relay",
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // 自签证书，下面按指纹校验
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("relay 没有证书")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if !strings.EqualFold(hex.EncodeToString(sum[:]), cfg.RelayCertSHA) {
				return errors.New("relay 证书指纹不符")
			}
			return nil
		},
	}
	c, err := tls.DialWithDialer(d, "tcp", cfg.Relay, conf)
	if err != nil {
		return nil, fmt.Errorf("连 relay：%w", err)
	}
	c.SetDeadline(time.Now().Add(relayTimeout))
	if _, err := fmt.Fprintf(c, "CAIBAO/1 %s %s\n", cfg.Token, target); err != nil {
		c.Close()
		return nil, err
	}
	line, err := readLine(c)
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("relay 无应答（token 不对？）：%w", err)
	}
	if line != "OK" {
		c.Close()
		return nil, fmt.Errorf("relay：%s", strings.TrimPrefix(line, "ERR "))
	}
	c.SetDeadline(time.Time{})
	return c, nil
}

// 逐字节读到 \n，不多读（OK 之后的数据属于隧道）
func readLine(r io.Reader) (string, error) {
	var b [1]byte
	var sb strings.Builder
	for sb.Len() < 512 {
		if _, err := r.Read(b[:]); err != nil {
			return "", err
		}
		if b[0] == '\n' {
			return strings.TrimRight(sb.String(), "\r"), nil
		}
		sb.WriteByte(b[0])
	}
	return "", errors.New("应答太长")
}

// 双向转发；client 侧可能已有缓冲数据。一边读完就半关闭另一边，两边都结束后返回
func spliceConn(client net.Conn, clientBuf *bufio.Reader, up net.Conn) (sent, recv int64) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sent, _ = io.Copy(up, clientBuf)
		closeWrite(up)
	}()
	recv, _ = io.Copy(client, up)
	closeWrite(client)
	wg.Wait()
	return
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
	} else {
		c.Close()
	}
}

func controlRequest(path string, timeout time.Duration) (*http.Response, error) {
	req, _ := http.NewRequest(http.MethodGet, "http://"+proxyAddr+controlPrefix+path, nil)
	req.Header.Set("X-Caibao-Control", cfg.ControlToken)
	hc := &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
	return hc.Do(req)
}

type agentHealth struct {
	PID                   int
	Started               string
	Active, Total, Failed int64
}

func healthCheck() (*agentHealth, error) {
	resp, err := controlRequest("health", time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("7891 端口上不是本机的 caibao Agent（HTTP %d）", resp.StatusCode)
	}
	var h agentHealth
	return &h, json.NewDecoder(resp.Body).Decode(&h)
}

// Agent 没在运行就拉起，最多等 5 秒：装了 Windows 服务就启动服务，否则后台启动进程
func ensureAgent() error {
	if _, err := healthCheck(); err == nil {
		return nil
	}
	if serviceInstalled() {
		copyAgentExe()
		if err := startService(); err == nil {
			return waitAgentHealthy()
		} else {
			fmt.Fprintf(os.Stderr, "caibao: %v，改为后台启动 Agent\n", err)
		}
	}
	if err := startAgent(); err != nil {
		return err
	}
	return waitAgentHealthy()
}

func waitAgentHealthy() error {
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, err := healthCheck(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("Agent 5 秒内没有就绪，看 %s", filepath.Join(dir, "agent.log"))
}

func startAgent() error {
	// 复制一份 caibao-agent 再运行，常驻进程不占用 caibao/caibaorun；脱离父进程的方式见 platform_*.go
	return spawnDetached(copyAgentExe(), "__agent")
}

// 把自己复制成 caibao-agent（常驻进程用这份，不占用 caibao/caibaorun），返回其路径
func copyAgentExe() string {
	exe := filepath.Join(dir, agentExe)
	self, err := os.Executable()
	if err != nil {
		return exe
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return exe
	}
	if old, err := os.ReadFile(exe); err == nil && bytes.Equal(old, b) {
		return exe
	}
	// 写不进去（还被占用）时说出来，否则跑起来的是旧版本还不知道
	if err := replaceFile(exe, b); err != nil {
		fmt.Fprintf(os.Stderr, "caibao: %s 没能换成新版本（%v），启动的还是旧版本\n", agentExe, err)
	}
	return exe
}

// 停止 Agent：装了服务就停服务；还有后台进程在跑（服务之外启动的）也一并停掉
func stopAgent() error {
	if serviceInstalled() {
		if err := stopService(); err != nil {
			return err
		}
		if _, err := healthCheck(); err != nil {
			return nil
		}
	}
	return stopAgentProcess()
}

// 通过控制接口停掉后台运行的 Agent 进程
func stopAgentProcess() error {
	h, _ := healthCheck()
	resp, err := controlRequest("stop", 2*time.Second)
	if err != nil {
		return err
	}
	resp.Body.Close()
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, err := healthCheck(); err != nil {
			// 端口关了进程不一定退出了；等它真正退出，restart 才能覆盖 caibao-agent.exe
			if h != nil {
				waitProcessExit(h.PID, 3*time.Second)
			}
			return nil
		}
	}
	return errors.New("Agent 3 秒内没有退出")
}

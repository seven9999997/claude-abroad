package daemon

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claude-abroad/internal/claudecfg"
	"claude-abroad/internal/gatesm"
	"claude-abroad/internal/preflight"
	"claude-abroad/internal/rules"
	"claude-abroad/internal/stack"
	"claude-abroad/internal/state"
)

// 本机代理端口（设计 10.2 第四层，M6-3b，docs/fallback-plan.md v1.1 第 3.2 节）：Claude Code 被托管设置指向
// 127.0.0.1 上的固定端口。只接受 CONNECT 和带完整地址的明文 HTTP（不带请求体），不做任何解密、不记请求内容。
//   - 未启用的各状态（DISABLED、ENABLING、RESTORING、RESTORED）一律回 403，带一句说明，不向外拨任何连接；
//   - 已启用：交给网络栈的 ServeProxyFlow——和接管流量同一个判定入口、同一个拨号入口、同一张连接表
//     （闸门由开变关时一起断开）；识别不出连接方进程的按 Claude 处理；
//   - abroadd 自己不往外拨：走代理经数据通道、直连经直连拨号模块（都在网络栈的 dispatch 里）。
const (
	cpMaxHeader = 16 << 10         // 请求头上限
	cpHandshake = 10 * time.Second // 读完请求头的时限
	cpMaxConns  = 64               // 同时连接数上限
	cpRetry     = 5 * time.Second  // 没监听上（端口被占用）时重试的间隔
	cpAcceptMax = time.Second      // Accept 持续出错时退避的上限
)

// ClaudeProxyStatus 是第四层的状态（状态接口用；不含路径和地址）。
type ClaudeProxyStatus struct {
	// v0.68：第四道的开关（默认关）。关着时只有 enabled、leftover，不报告托管设置和端口（界面写“未开启”，不是“未生效”）。
	Enabled   bool              `json:"enabled"`
	Managed   bool              `json:"managed,omitempty"`   // v0.75：同时写了托管设置（管本机所有 Claude Code）；假时只监听
	TestMode  bool              `json:"test_mode,omitempty"` // 开发构建只管测试目标：打开只监听，不写托管设置
	Leftover  bool              `json:"leftover,omitempty"`  // 关着，但托管设置目录里还有我们这个名字的文件（要用户自己处理）
	Settings  *claudecfg.Status `json:"settings,omitempty"`  // 托管设置的自检（接了才有）
	Listening bool              `json:"listening"`           // 本机代理端口在听
	Port      int               `json:"port,omitempty"`
	ListenErr string            `json:"listen_error,omitempty"` // 没在听的原因（端口被占用等）
	Effective bool              `json:"effective"`              // 托管设置生效且端口在听
	// 启动以来的计数和最近的连接（给第四层的真机实测 R21–R23 用；只有域名，不含地址）。
	Accepted int64             `json:"accepted,omitempty"` // 启用时进入判定的连接数
	Refused  int64             `json:"refused,omitempty"`  // 未启用时回 403 的连接数
	Recent   []ClaudeProxyConn `json:"recent"`             // 最近的连接（最多 16 条，新的在前）
}

// ClaudeProxyConn 是经本机代理端口的一条连接（不含地址）。
type ClaudeProxyConn struct {
	At     time.Time `json:"at"`
	App    string    `json:"app"`            // 识别出的程序（识别不出时 unknown，按 Claude 处理）
	Claude bool      `json:"claude"`         // 是否按 Claude 处理
	Host   string    `json:"host,omitempty"` // 目的域名（目的是 IP 时为空）
	Action string    `json:"action"`         // 判定：proxy、direct、block；未启用时 refused
	Exit   string    `json:"exit,omitempty"` // 走代理时的出口标签
	OK     bool      `json:"ok"`             // 接通了
}

const cpRecentMax = 16

type claudeProxy struct {
	d         *Daemon
	addr      string
	retry     time.Duration // 0 用 cpRetry
	handshake time.Duration // 0 用 cpHandshake
	listen    func(addr string) (net.Listener, error)

	lmu  sync.Mutex // 保护 ln、port、err（重试协程会改）
	ln   net.Listener
	port int
	err  string

	active   atomic.Int64
	refused  atomic.Int64 // 未启用时回 403 的次数
	accepted atomic.Int64 // 启用时进入判定的连接数
	rmu      sync.Mutex
	recent   []ClaudeProxyConn // 新的在前
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup
	ctx      context.Context
	cancel   context.CancelFunc
}

// startClaudeProxy 在启动时、第四道的开关打开着时在 Options.ClaudeProxyAddr 上监听（必须是回环地址）。监听失败（端口
// 被占用）时 abroadd 照常启动，状态里标出“第四层未生效”，冲突检查里按“必须处理”列出，并按间隔重试。
// 开关关着（默认）、已卸载时不监听。
func (d *Daemon) startClaudeProxy() {
	addr := d.opts.ClaudeProxyAddr
	if addr == "" || !d.cpOn.Load() || d.uninstalled() {
		return
	}
	cp := d.newClaudeProxy()
	d.cpMu.Lock()
	d.cproxy = cp
	d.cpMu.Unlock()
	if !validCPAddr(addr) {
		cp.err = "本机代理端口只能监听回环地址"
		d.events.Add("claude_proxy", "listen_failed", cp.err)
		return // 配置错误：不重试
	}
	if !cp.tryListen() {
		d.events.Add("claude_proxy", "listen_failed", cp.err)
		cp.wg.Add(1)
		go cp.retryLoop()
	}
}

func (d *Daemon) newClaudeProxy() *claudeProxy {
	listen := d.cpListen
	if listen == nil {
		listen = listenLoopbackTCP
	}
	cp := &claudeProxy{d: d, addr: d.opts.ClaudeProxyAddr, retry: d.opts.ClaudeProxyRetry, handshake: d.opts.ClaudeProxyHandshake,
		conns: map[net.Conn]struct{}{}, listen: listen}
	cp.ctx, cp.cancel = context.WithCancel(context.Background())
	return cp
}

func validCPAddr(addr string) bool {
	ap, err := netip.ParseAddrPort(addr)
	return err == nil && ap.Addr().IsLoopback()
}

// listenClaudeProxyOnce 是打开第四道时的监听：只试一次，监听不上就返回错误（调用方回到关的状态），不进重试。
func (d *Daemon) listenClaudeProxyOnce() (*claudeProxy, error) {
	if !validCPAddr(d.opts.ClaudeProxyAddr) {
		return nil, errors.New("本机代理端口只能监听回环地址")
	}
	cp := d.newClaudeProxy()
	if !cp.tryListen() {
		err := errors.New(cp.err)
		cp.stop()
		return nil, err
	}
	return cp, nil
}

// listenLoopbackTCP 是唯一的监听：地址在 startClaudeProxy 里已校验是回环（源码检查要求本文件有 IsLoopback 校验）。
func listenLoopbackTCP(addr string) (net.Listener, error) { return net.Listen("tcp", addr) }

// tryListen 监听一次；成功时开始接受连接。
func (cp *claudeProxy) tryListen() bool {
	ln, err := cp.listen(cp.addr)
	cp.lmu.Lock()
	defer cp.lmu.Unlock()
	if err != nil {
		cp.err = "端口被别的程序占着或不能监听"
		return false
	}
	cp.ln, cp.err = ln, ""
	if ta, ok := ln.Addr().(*net.TCPAddr); ok {
		cp.port = ta.Port
	}
	cp.wg.Add(1)
	go cp.acceptLoop(ln)
	return true
}

// retryLoop：端口被占用时按固定间隔重试，监听上之后记一条恢复事件并停止（冲突检查读当前状态，自动解除）。
func (cp *claudeProxy) retryLoop() {
	defer cp.wg.Done()
	iv := cp.retry
	if iv <= 0 {
		iv = cpRetry
	}
	t := time.NewTicker(iv)
	defer t.Stop()
	for {
		select {
		case <-cp.ctx.Done():
			return
		case <-t.C:
		}
		if cp.tryListen() {
			cp.d.events.Add("claude_proxy", "listen_recovered", "")
			return
		}
	}
}

// listening 报告端口在听；状态和冲突检查读它。
func (cp *claudeProxy) listening() (bool, int, string) {
	cp.lmu.Lock()
	defer cp.lmu.Unlock()
	return cp.ln != nil, cp.port, cp.err
}

func (cp *claudeProxy) stop() {
	if cp == nil {
		return
	}
	cp.cancel()
	cp.lmu.Lock()
	if cp.ln != nil {
		cp.ln.Close()
		cp.ln, cp.port, cp.err = nil, 0, "已停止"
	}
	cp.lmu.Unlock()
	cp.mu.Lock()
	for c := range cp.conns {
		c.Close()
	}
	cp.mu.Unlock()
	cp.wg.Wait()
}

func (cp *claudeProxy) acceptLoop(ln net.Listener) {
	defer cp.wg.Done()
	var backoff time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			if cp.ctx.Err() != nil {
				return
			}
			// 持续性错误（文件描述符用尽等）：退避，不空转占满一个核
			if backoff == 0 {
				backoff = 5 * time.Millisecond
			} else if backoff *= 2; backoff > cpAcceptMax {
				backoff = cpAcceptMax
			}
			select {
			case <-cp.ctx.Done():
				return
			case <-time.After(backoff):
			}
			continue
		}
		backoff = 0
		if cp.active.Add(1) > cpMaxConns {
			cp.active.Add(-1)
			writeProxyError(c, http.StatusServiceUnavailable, "too_many_connections", "同时连接数已到上限")
			c.Close()
			continue
		}
		cp.mu.Lock()
		cp.conns[c] = struct{}{}
		cp.mu.Unlock()
		cp.wg.Add(1)
		go func() {
			defer cp.wg.Done()
			defer cp.active.Add(-1)
			defer func() {
				cp.mu.Lock()
				delete(cp.conns, c)
				cp.mu.Unlock()
				c.Close()
			}()
			cp.handle(c)
		}()
	}
}

// writeProxyError 回一个错误应答：响应头 X-Claude-Abroad 是纯 ASCII 的短代码（各家 HTTP 客户端对头里的非 ASCII
// 容忍度不一，不能让“解析响应失败”盖过真正的原因），中文说明在正文里。
func writeProxyError(c net.Conn, code int, short, why string) {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	body := "Claude 出国：" + why + "\n"
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\nX-Claude-Abroad: %s\r\n\r\n%s",
		code, http.StatusText(code), len(body), short, body)
}

// 拒绝的说明（未启用时）。
const cpNotEnabled = "现在不是已启用状态（回国、停用或正在切换），Claude 出国不允许 Claude Code 联网"

// target 解析出的目的地。
type cpTarget struct {
	host string
	ip   netip.Addr
	port uint16
}

func parseTarget(hostport string, defPort uint16) (cpTarget, bool) {
	h, p, err := net.SplitHostPort(hostport)
	if err != nil {
		h, p = hostport, ""
	}
	t := cpTarget{port: defPort}
	if p != "" {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return t, false
		}
		t.port = uint16(n)
	}
	if t.port == 0 {
		return t, false
	}
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	if a, err := netip.ParseAddr(h); err == nil {
		a = a.Unmap()
		// 回环、未指定、组播、链路本地：不经这个端口（也挡住指向端口自己的转圈）
		if a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.Zone() != "" {
			return t, false
		}
		t.ip = a
		return t, true
	}
	n, err := rules.NormalizeName(h)
	if err != nil || n == "localhost" || strings.HasSuffix(n, ".localhost") {
		return t, false
	}
	t.host = n
	return t, true
}

// prefixConn 让网络栈先读到已经缓冲的字节（请求头之后客户端早发的、或改写后的明文 HTTP 请求），再读连接本身。
type prefixConn struct {
	net.Conn
	r io.Reader
}

func (c *prefixConn) Read(b []byte) (int, error) { return c.r.Read(b) }
func (c *prefixConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}

func (cp *claudeProxy) handle(c net.Conn) {
	hs := cp.handshake
	if hs <= 0 {
		hs = cpHandshake
	}
	_ = c.SetReadDeadline(time.Now().Add(hs))
	lr := &io.LimitedReader{R: c, N: cpMaxHeader}
	br := bufio.NewReaderSize(lr, 4096)
	req, err := http.ReadRequest(br)
	if err != nil {
		if lr.N <= 0 {
			writeProxyError(c, http.StatusRequestHeaderFieldsTooLarge, "header_too_large", "请求头太大")
		} else {
			writeProxyError(c, http.StatusBadRequest, "bad_request", "请求不合法或超时")
		}
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	lr.N = math.MaxInt64

	var t cpTarget
	var ok bool
	var first []byte // 明文 HTTP：改写成相对地址后的请求头
	switch {
	case req.Method == http.MethodConnect:
		t, ok = parseTarget(req.Host, 0)
	case req.URL != nil && req.URL.Scheme == "http" && req.URL.Host != "":
		if req.ContentLength != 0 || len(req.TransferEncoding) > 0 {
			writeProxyError(c, http.StatusNotImplemented, "body_unsupported", "明文 HTTP 不支持带请求体")
			return
		}
		t, ok = parseTarget(req.URL.Host, 80)
		first = rewritePlain(req)
	default:
		writeProxyError(c, http.StatusMethodNotAllowed, "method_unsupported", "只支持 CONNECT 和带完整地址的明文 HTTP")
		return
	}
	if !ok {
		writeProxyError(c, http.StatusForbidden, "bad_target", "目的地不合法（不经这个端口访问本机和局域网链路地址）")
		return
	}
	if cp.d.fileState() != state.Enabled {
		cp.refused.Add(1)
		cp.record(ClaudeProxyConn{At: time.Now().UTC(), App: "-", Host: t.host, Action: "refused"})
		writeProxyError(c, http.StatusForbidden, "not_enabled", cpNotEnabled)
		return
	}
	dp := cp.d.opts.Sys.Data
	if dp == nil || dp.proxy == nil {
		writeProxyError(c, http.StatusServiceUnavailable, "no_dataplane", "数据面没有接上")
		return
	}
	src, _ := netip.ParseAddrPort(c.RemoteAddr().String())
	local, _ := netip.ParseAddrPort(c.LocalAddr().String())
	var rd io.Reader = br
	if first != nil {
		rd = io.MultiReader(bytes.NewReader(first), br)
	}
	pc := &prefixConn{Conn: c, r: rd}
	isConnect := req.Method == http.MethodConnect
	cp.accepted.Add(1)
	observe := func(app string, claude bool, dec rules.Decision, ok bool) {
		rec := ClaudeProxyConn{At: time.Now().UTC(), App: app, Claude: claude, Host: t.host, Action: dec.Action.Kind.String(), OK: ok}
		if dec.Action.Kind == rules.Proxy {
			rec.Exit = dec.Action.Exit
		}
		cp.record(rec)
	}
	dp.proxy.ServeProxyFlow(cp.ctx, stack.ProxyFlow{Src: src, Local: local, Host: t.host, IP: t.ip, Port: t.port, Observe: observe}, pc, func(ok bool) error {
		if !ok {
			writeProxyError(c, http.StatusForbidden, "denied", "按规则拒绝，或闸门关着（Claude 只能走主代理）")
			return nil
		}
		if isConnect {
			_, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
			return err
		}
		return nil
	})
}

// rewritePlain 把带完整地址的明文 HTTP 请求改写成发给目的地的形式（相对地址、去掉逐跳的代理头、一次一个请求）。
func rewritePlain(req *http.Request) []byte {
	var b bytes.Buffer
	uri := req.URL.RequestURI()
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: %s\r\n", req.Method, uri, req.URL.Host)
	h := req.Header.Clone()
	for _, k := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive", "Content-Length", "Transfer-Encoding", "Upgrade"} {
		h.Del(k)
	}
	_ = h.Write(&b)
	b.WriteString("Connection: close\r\n\r\n")
	return b.Bytes()
}

func (cp *claudeProxy) record(c ClaudeProxyConn) {
	cp.rmu.Lock()
	defer cp.rmu.Unlock()
	cp.recent = append([]ClaudeProxyConn{c}, cp.recent...)
	if len(cp.recent) > cpRecentMax {
		cp.recent = cp.recent[:cpRecentMax]
	}
}

func (cp *claudeProxy) recentCopy() []ClaudeProxyConn {
	cp.rmu.Lock()
	defer cp.rmu.Unlock()
	return append([]ClaudeProxyConn{}, cp.recent...)
}

// claudeCodeStatus 是第四层的状态：开关、托管设置的自检加本机代理端口。没有开关的安装（没打开启动管控）为 nil。
func (d *Daemon) claudeCodeStatus() *ClaudeProxyStatus {
	if !d.cpAvailable() {
		return nil
	}
	s := d.opts.Sys.ClaudeSettings
	st := &ClaudeProxyStatus{Enabled: d.cpOn.Load(), Managed: d.cpManaged.Load(), TestMode: d.cpTestMode(), Recent: []ClaudeProxyConn{}}
	if !st.Enabled { // 关着：不报告托管设置的自检和端口（“未开启”，和“未生效”区分开），只提示留下的文件
		st.Leftover = s != nil && s.Present()
		return st
	}
	if s != nil && st.Managed {
		cs := s.Check()
		st.Settings = &cs
	}
	if cp := d.curCP(); cp != nil {
		st.Listening, st.Port, st.ListenErr = cp.listening()
		st.Accepted, st.Refused, st.Recent = cp.accepted.Load(), cp.refused.Load(), cp.recentCopy()
		if st.Recent == nil {
			st.Recent = []ClaudeProxyConn{}
		}
	}
	// v0.75：只监听时端口在听就算生效（哪些账号走它由账号自己的 settings 决定）；管所有时还要托管设置生效。
	st.Effective = st.Listening && (!st.Managed || (st.Settings != nil && st.Settings.Effective))
	return st
}

// claudeProxyDown 报告本机代理端口没在听（冲突检查的“必须处理”项用）。第四道关着、没配置端口时为 false。
func (d *Daemon) claudeProxyDown() bool {
	cp := d.curCP()
	if cp == nil || !d.cpOn.Load() {
		return false
	}
	ok, _, _ := cp.listening()
	return !ok
}

// preflightChecker 取出系统依赖里的冲突检查器（真实系统和测试用的 PreflightHints）；没有时为 nil。
func preflightChecker(p state.Preflight) *preflight.Checker {
	switch v := p.(type) {
	case realPreflight:
		return v.C
	case PreflightHints:
		return v.C
	case *PreflightHints:
		return v.C
	}
	return nil
}

// checkIntegrity 启动时做一次完整性校验（M6-7；补审返工：在恢复状态和启动虚拟机管理器之前）。不通过时：记事件，
// 闸门加专门的原因 integrity（一直在，不靠停用成功保证），之后不拉起虚拟机（见 Start）；断网规则照常由恢复流程或 guard
// 保证；回国、卸载照常可用。运行中被替换不会发现，下次启动时发现。
func (d *Daemon) checkIntegrity() {
	c := d.opts.Sys.Integrity
	if c == nil {
		return
	}
	r := c.Check()
	d.integrity = &r
	if r.OK {
		return
	}
	d.events.Add("integrity", "failed", r.Summary())
	d.gate.AddReason(gatesm.ReasonIntegrity, r.Summary())
}

// integrityBad 报告完整性校验做了且不通过。
func (d *Daemon) integrityBad() bool { return d.integrity != nil && !d.integrity.OK }

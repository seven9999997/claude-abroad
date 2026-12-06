// 本地 DNS（在 Agent 里）：127.0.0.1:53 收 UDP/TCP 查询，经 relay 用 DNS-over-TCP 交给上游（默认 1.1.1.1:53），
// 本机不向路由器或运营商发这些查询。
//
//   - 到上游只保持一条连接，多个查询按 ID 复用；断开或 5 秒没有应答就换新连接
//   - Windows 用 NRPT 规则、macOS 用 /etc/resolver 只把 dnsDomains() 指到这里（caibao dns on/off，要管理员），其他域名照旧走系统 DNS
//   - Agent 不在运行时这些域名解析不了，caibao dns off 恢复
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	defaultDNSUpstream = "1.1.1.1:53"
	dnsTimeout         = 5 * time.Second
	dnsIdle            = 20 * time.Second // 上游连接空闲超过这么久就重连，免得用到已经被中间设备丢掉的连接
	nrptComment        = "caibao"
)

var defaultDNSDomains = []string{"anthropic.com", "claude.ai", "claude.com"}

func dnsListenAddr() string {
	if cfg.DNSListen != "" {
		return cfg.DNSListen
	}
	return defaultDNSListen
}

func dnsUpstreamAddr() string {
	if cfg.DNSUpstream != "" {
		return cfg.DNSUpstream
	}
	return defaultDNSUpstream
}

func dnsDomains() []string {
	if len(cfg.DNSDomains) > 0 {
		return cfg.DNSDomains
	}
	return defaultDNSDomains
}

type dnsForwarder struct {
	a    *agent
	dial func(target string) (net.Conn, error) // dialRelay；测试里换成假上游
	mu   sync.Mutex
	conn *dnsConn
}

// 到上游的一条 DNS-over-TCP 连接；查询 ID 改写成本连接内唯一的，应答回来再改回去
type dnsConn struct {
	net.Conn
	wmu     sync.Mutex // 只管写；不能拿着 mu 写网络，否则 readLoop 分发应答时要等 mu，会和上游互相卡住
	mu      sync.Mutex
	next    uint16
	pending map[uint16]chan []byte
	dead    bool
	last    time.Time
}

var errDNSConnClosed = errors.New("上游连接已断开")

func (a *agent) startDNS() {
	f := &dnsForwarder{a: a, dial: dialRelay}
	pc, err := net.ListenPacket("udp", dnsListenAddr())
	if err != nil {
		a.logf("DNS 监听 %s 失败，本地 DNS 不可用：%v", dnsListenAddr(), err)
		return
	}
	if ln, err := net.Listen("tcp", dnsListenAddr()); err != nil {
		a.logf("DNS TCP 监听 %s 失败（只有 UDP）：%v", dnsListenAddr(), err)
	} else {
		go f.serveTCP(ln)
	}
	a.logf("DNS 监听 %s，上游 %s（经 relay）", dnsListenAddr(), dnsUpstreamAddr())
	go f.serveUDP(pc)
}

func (f *dnsForwarder) serveUDP(pc net.PacketConn) {
	buf := make([]byte, 65535)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue // Windows 上之前发的包被 ICMP 拒收时，下一次读会报错，忽略
		}
		q := append([]byte(nil), buf[:n]...)
		go func() {
			resp := f.answer(q)
			if resp == nil {
				return
			}
			if len(resp) > udpLimit(q) {
				resp = dnsReply(resp, resp[3]&0x0f, true)
			}
			pc.WriteTo(resp, addr)
		}()
	}
}

func (f *dnsForwarder) serveTCP(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		go func() {
			defer c.Close()
			for {
				c.SetDeadline(time.Now().Add(10 * time.Second))
				q, err := readDNSMsg(c)
				if err != nil {
					return
				}
				resp := f.answer(q)
				if resp == nil || writeDNSMsg(c, resp) != nil {
					return
				}
			}
		}()
	}
}

// 转发一个查询并记日志；上游失败时回 SERVFAIL，格式不对的包不回
func (f *dnsForwarder) answer(q []byte) []byte {
	name, qtype, _, ok := dnsQuestion(q)
	if !ok {
		return nil
	}
	t0 := time.Now()
	resp, err := f.query(q)
	if err != nil {
		f.a.logf("DNS %s %s 失败（%v）：%v", name, qtype, time.Since(t0).Round(time.Millisecond), err)
		return dnsReply(q, 2, false)
	}
	f.a.logf("DNS %s %s rcode=%d 应答 %d 条 用时 %v", name, qtype, resp[3]&0x0f,
		binary.BigEndian.Uint16(resp[6:8]), time.Since(t0).Round(time.Millisecond))
	return resp
}

// 连接中途断开的重试一次；连 relay 本身失败不重试（dialRelay 已经等过超时）
func (f *dnsForwarder) query(q []byte) ([]byte, error) {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		var c *dnsConn
		if c, err = f.current(); err != nil {
			return nil, err
		}
		var resp []byte
		if resp, err = c.exchange(q); err == nil {
			return resp, nil
		}
		if !errors.Is(err, errDNSConnClosed) {
			return nil, err
		}
	}
	return nil, err
}

func (f *dnsForwarder) current() (*dnsConn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.conn; c != nil {
		c.mu.Lock()
		usable := !c.dead && time.Since(c.last) < dnsIdle
		c.mu.Unlock()
		if usable {
			return c, nil
		}
		c.fail()
	}
	up, err := f.dial(dnsUpstreamAddr())
	if err != nil {
		return nil, err
	}
	c := &dnsConn{Conn: up, pending: map[uint16]chan []byte{}, last: time.Now()}
	f.conn = c
	go c.readLoop()
	return c, nil
}

func (c *dnsConn) exchange(q []byte) ([]byte, error) {
	ch := make(chan []byte, 1)
	c.mu.Lock()
	if c.dead {
		c.mu.Unlock()
		return nil, errDNSConnClosed
	}
	id := c.next
	for c.pending[id] != nil {
		id++
	}
	c.next = id + 1
	c.pending[id] = ch
	c.last = time.Now()
	c.mu.Unlock()
	m := append([]byte(nil), q...)
	binary.BigEndian.PutUint16(m, id)
	c.wmu.Lock()
	c.SetWriteDeadline(time.Now().Add(dnsTimeout))
	err := writeDNSMsg(c.Conn, m)
	c.wmu.Unlock()
	if err != nil {
		c.fail()
		return nil, errDNSConnClosed
	}
	select {
	case resp, ok := <-ch:
		if !ok {
			return nil, errDNSConnClosed
		}
		binary.BigEndian.PutUint16(resp, binary.BigEndian.Uint16(q))
		return resp, nil
	case <-time.After(dnsTimeout):
		// 连接可能已经无声断开，丢掉它，后面的查询换新连接
		c.fail()
		return nil, errors.New("上游 5 秒没有应答")
	}
}

func (c *dnsConn) readLoop() {
	for {
		m, err := readDNSMsg(c.Conn)
		if err != nil {
			c.fail()
			return
		}
		if len(m) < 12 {
			continue
		}
		id := binary.BigEndian.Uint16(m)
		c.mu.Lock()
		ch := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
}

// 标记断开，等待中的查询都收到 errDNSConnClosed
func (c *dnsConn) fail() {
	c.mu.Lock()
	if !c.dead {
		c.dead = true
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
	}
	c.mu.Unlock()
	c.Close()
}

func readDNSMsg(r io.Reader) ([]byte, error) {
	var l [2]byte
	if _, err := io.ReadFull(r, l[:]); err != nil {
		return nil, err
	}
	m := make([]byte, binary.BigEndian.Uint16(l[:]))
	_, err := io.ReadFull(r, m)
	return m, err
}

func writeDNSMsg(w io.Writer, m []byte) error {
	b := make([]byte, 2+len(m))
	binary.BigEndian.PutUint16(b, uint16(len(m)))
	copy(b[2:], m)
	_, err := w.Write(b)
	return err
}

var dnsTypeNames = map[uint16]string{1: "A", 5: "CNAME", 12: "PTR", 15: "MX", 16: "TXT", 28: "AAAA", 33: "SRV", 65: "HTTPS"}

// 第一个问题的域名、类型和结束位置（查询里不会有名字压缩）
func dnsQuestion(m []byte) (name, qtype string, end int, ok bool) {
	if len(m) < 12 || binary.BigEndian.Uint16(m[4:6]) == 0 {
		return
	}
	var labels []string
	i := 12
	for {
		if i >= len(m) {
			return
		}
		l := int(m[i])
		i++
		if l == 0 {
			break
		}
		if l&0xc0 != 0 || i+l > len(m) {
			return
		}
		labels = append(labels, string(m[i:i+l]))
		i += l
	}
	if i+4 > len(m) {
		return
	}
	t := binary.BigEndian.Uint16(m[i:])
	if qtype = dnsTypeNames[t]; qtype == "" {
		qtype = fmt.Sprintf("TYPE%d", t)
	}
	return strings.Join(labels, ".") + ".", qtype, i + 4, true
}

// 客户端能收的 UDP 应答大小：查询带 EDNS OPT 就按它声明的，否则 512
func udpLimit(q []byte) int {
	_, _, end, ok := dnsQuestion(q)
	if ok && binary.BigEndian.Uint16(q[10:12]) > 0 && end+5 <= len(q) && q[end] == 0 && binary.BigEndian.Uint16(q[end+1:]) == 41 {
		if n := int(binary.BigEndian.Uint16(q[end+3:])); n > 512 {
			return n
		}
	}
	return 512
}

// 只留头和问题的应答：上游失败时回 rcode（SERVFAIL=2）；tc=true 时标记截断，让客户端改用 TCP
func dnsReply(m []byte, rcode byte, tc bool) []byte {
	_, _, end, ok := dnsQuestion(m)
	if !ok {
		end = 12
	}
	r := append([]byte(nil), m[:end]...)
	r[2] |= 0x80 // QR
	if tc {
		r[2] |= 0x02
	}
	r[3] = r[3]&0x70 | 0x80 | rcode // RA
	qd := uint16(0)
	if ok {
		qd = 1
	}
	binary.BigEndian.PutUint16(r[4:], qd)
	clear(r[6:12])
	return r
}

// ---- caibao dns on|off|（状态）----

// 直接向本地 DNS 查一次 A 记录
func dnsProbe(addr, name string) ([]string, error) {
	q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(name, ".") {
		q = append(append(q, byte(len(l))), l...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	c, err := net.DialTimeout("udp", addr, time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second)) // 第一次查询要先连 relay，约 2 秒
	if _, err := c.Write(q); err != nil {
		return nil, err
	}
	m := make([]byte, 4096)
	n, err := c.Read(m)
	if err != nil {
		return nil, err
	}
	m = m[:n]
	if n < 12 || m[3]&0x0f != 0 {
		return nil, fmt.Errorf("应答 rcode=%d", m[3]&0x0f)
	}
	_, _, i, ok := dnsQuestion(m)
	if !ok {
		return nil, errors.New("应答格式不对")
	}
	var ips []string
	for an := binary.BigEndian.Uint16(m[6:8]); an > 0 && i < n; an-- {
		for i < n && m[i] != 0 && m[i]&0xc0 == 0 { // 跳过名字
			i += int(m[i]) + 1
		}
		if i < n && m[i]&0xc0 == 0xc0 {
			i += 2
		} else {
			i++
		}
		if i+10 > n {
			break
		}
		typ, rdlen := binary.BigEndian.Uint16(m[i:]), int(binary.BigEndian.Uint16(m[i+8:]))
		i += 10
		if typ == 1 && rdlen == 4 && i+4 <= n {
			ips = append(ips, net.IP(m[i:i+4]).String())
		}
		i += rdlen
	}
	if len(ips) == 0 {
		return nil, errors.New("没有 A 记录")
	}
	return ips, nil
}

func validDomain(d string) bool {
	if d == "" || len(d) > 253 || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
		return false
	}
	for _, r := range d {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

// ---- caibao dns on|off|（状态）；改系统规则的部分见 platform_*.go 的 dnsApply/dnsRules ----

func dnsCommand(arg string) error {
	switch arg {
	case "":
		dnsStatus()
		return nil
	case "on", "off":
	default:
		return errors.New("用法：caibao dns [on|off]")
	}
	if !isElevated() {
		return errors.New(dnsNeedAdmin)
	}
	domains := dnsDomains()
	for _, d := range domains {
		if !validDomain(d) {
			return fmt.Errorf("dns_domains 里有不合法的域名：%q", d)
		}
	}
	if err := dnsApply(arg == "on", domains); err != nil {
		return err
	}
	if arg == "on" {
		fmt.Printf("已添加 DNS 规则：%s 的解析交给本地 DNS %s（经 relay）\n", strings.Join(domains, "、"), dnsListenAddr())
		fmt.Println("Agent 不在运行时这些域名解析不了，用 caibao dns off 恢复")
	} else {
		fmt.Println("已删除 caibao 的 DNS 规则，解析恢复走系统 DNS")
	}
	dnsStatus()
	return nil
}

func dnsStatus() {
	rules, err := dnsRules()
	switch {
	case err != nil:
		fmt.Println("DNS 规则：", err)
	case len(rules) == 0:
		fmt.Println("DNS 规则：没有（caibao dns on 开启），Claude 域名走系统 DNS")
	default:
		fmt.Printf("DNS 规则：%s → %s\n", strings.Join(rules, " "), dnsListenAddr())
	}
	t0 := time.Now()
	if ips, err := dnsProbe(dnsListenAddr(), "api.anthropic.com"); err != nil {
		fmt.Println("本地 DNS：不通", err)
	} else {
		fmt.Printf("本地 DNS：api.anthropic.com → %s（经 relay，%dms）\n", strings.Join(ips, ","), time.Since(t0).Milliseconds())
	}
}

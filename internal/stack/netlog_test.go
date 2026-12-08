package stack

import (
	"net/netip"
	"testing"
	"time"

	"claude-abroad/internal/netlog"
)

// waitRecords 等到符合条件的记录至少有 n 条（判定和记录在处理连接的 goroutine 里，拨号返回时可能还没记）。
func waitRecords(t *testing.T, l *netlog.Log, f netlog.Filter, n int) []netlog.Record {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		rs := l.List(f)
		if len(rs) >= n || time.Now().After(deadline) {
			return rs
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestNetLogRecordsByApp(t *testing.T) {
	e := newM3Env(t, m3Rules)
	l := netlog.New(e.clock.now)
	e.p.SetNetLog(l)

	// 关着时：不记
	fa := e.lookupA(t, "off.example")
	c, err := e.cl.dialFrom(portC, netip.AddrPortFrom(fa, 443), ioWait)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	time.Sleep(50 * time.Millisecond)
	if n := l.Status().Count; n != 0 {
		t.Fatalf("没打开时不应有记录，有 %d 条", n)
	}

	l.Start(5)
	// DNS：应用在后台补上
	fd := e.lookupA(t, "direct.example")
	rs := waitRecords(t, l, netlog.Filter{Kind: netlog.KindDNS, App: "com.app"}, 1)
	if len(rs) != 1 || rs[0].Domain != "direct.example" || rs[0].QType != "A" || rs[0].RCode != "NOERROR" || rs[0].Answer != "fake" {
		t.Fatalf("DNS 记录不对：%+v", rs)
	}

	// 直连（com.app.c 的规则）
	c, err = e.cl.dialFrom(portC+1, netip.AddrPortFrom(fd, 443), ioWait)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// 走分流出口（com.app.a）
	fp := e.lookupA(t, "proxy.example")
	c2, err := e.cl.dialFrom(portA+1, netip.AddrPortFrom(fp, 443), ioWait)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	// Claude 进程：不管应用规则，走主代理
	fc := e.lookupA(t, "claude.example")
	c3, err := e.cl.dialFrom(portClaude+1, netip.AddrPortFrom(fc, 443), ioWait)
	if err != nil {
		t.Fatal(err)
	}
	defer c3.Close()

	conns := waitRecords(t, l, netlog.Filter{Kind: "conn"}, 3)
	byDomain := map[string]netlog.Record{}
	for _, r := range conns {
		byDomain[r.Domain] = r
	}
	if r := byDomain["direct.example"]; r.App != "com.app.c" || r.Action != "direct" || r.Result != netlog.ResultOK || r.DomainFrom != "fake" || r.Dst != ":443" {
		t.Errorf("直连记录不对：%+v", r)
	}
	if r := byDomain["proxy.example"]; r.App != "com.app.a" || r.Action != "proxy:wg-a" || r.Result != netlog.ResultOK {
		t.Errorf("分流出口记录不对：%+v", r)
	}
	if r := byDomain["claude.example"]; !r.Claude || r.Action != "proxy:main" || r.Reason != "claude_process" {
		t.Errorf("Claude 记录不对：%+v", r)
	}
}

func TestNetLogRejected(t *testing.T) {
	e := newM3Env(t, m3Rules)
	l := netlog.New(e.clock.now)
	e.p.SetNetLog(l)
	l.Start(5)
	// 假地址段里没分配过的地址：判定之前就拒
	if c, err := e.cl.dialFrom(portA+2, netip.MustParseAddrPort("198.19.250.7:443"), 300*time.Millisecond); err == nil {
		c.Close()
		t.Fatal("没有映射的假地址应当被拒")
	}
	rs := waitRecords(t, l, netlog.Filter{Problem: true}, 1)
	if len(rs) == 0 || rs[0].Result != netlog.ResultRejected || rs[0].Reason != rejNoMapping || rs[0].App != "" {
		t.Fatalf("拒绝记录不对：%+v", rs)
	}
	// 关掉之后 DNS 观察回调也摘掉
	e.p.SetNetLog(nil)
	before := l.Status().Count
	e.lookupA(t, "after.example")
	if l.Status().Count != before {
		t.Fatal("SetNetLog(nil) 之后不应再记")
	}
}

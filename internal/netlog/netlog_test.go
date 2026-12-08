package netlog

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTest() (*Log, *clock) {
	c := &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	return New(c.now), c
}

func TestOffByDefaultAndExpires(t *testing.T) {
	l, c := newTest()
	if l.On() || l.Add(Record{Kind: KindTCP}) != 0 {
		t.Fatal("默认应当不记录")
	}
	st := l.Start(0)
	if !st.On || st.Until.Sub(c.t) != DefaultMinutes*time.Minute {
		t.Fatalf("默认时长不对：%+v", st)
	}
	if l.Add(Record{Kind: KindTCP}) == 0 {
		t.Fatal("打开后应当记录")
	}
	c.t = c.t.Add(DefaultMinutes * time.Minute)
	if l.On() || l.Add(Record{Kind: KindTCP}) != 0 {
		t.Fatal("到时应当自动停")
	}
	if l.Status().Count != 1 {
		t.Fatal("自动停不清空")
	}
	if st := l.Start(10000); st.Until.Sub(c.t) != MaxMinutes*time.Minute {
		t.Fatalf("超过上限应按上限：%v", st.Until.Sub(c.t))
	}
	l.Stop()
	if l.On() {
		t.Fatal("Stop 之后应当不记录")
	}
}

func TestNilLogIsOff(t *testing.T) {
	var l *Log
	if l.On() || l.Add(Record{}) != 0 {
		t.Fatal("nil 应当不记录")
	}
	l.SetApp(1, "x", false) // 不崩
}

func TestRingOverflowAndSetApp(t *testing.T) {
	l, _ := newTest()
	l.Start(5)
	first := l.Add(Record{Kind: KindDNS, Domain: "a.example"})
	for i := 0; i < Capacity; i++ {
		l.Add(Record{Kind: KindTCP, Action: "proxy:main", Result: ResultOK})
	}
	st := l.Status()
	if st.Count != Capacity || st.Dropped != 1 {
		t.Fatalf("满了应当丢最旧的一条：%+v", st)
	}
	l.SetApp(first, "com.example", false) // 已被挤掉：什么都不做
	for _, r := range l.List(Filter{Limit: Capacity}) {
		if r.App == "com.example" {
			t.Fatal("被挤掉的记录不应被改到别的记录上")
		}
	}
	last := l.Add(Record{Kind: KindDNS, Domain: "b.example"})
	l.SetApp(last, "com.apple.Safari", true)
	rs := l.List(Filter{Kind: KindDNS})
	if len(rs) != 1 || rs[0].App != "com.apple.Safari" || !rs[0].Claude || rs[0].ID != last {
		t.Fatalf("SetApp 没补上：%+v", rs)
	}
}

func TestFilter(t *testing.T) {
	l, _ := newTest()
	l.Start(5)
	l.Add(Record{Kind: KindDNS, Domain: "api.anthropic.com", RCode: "NOERROR", Answer: "fake"})
	l.Add(Record{Kind: KindDNS, Domain: "bad.example", RCode: "SERVFAIL"})
	l.Add(Record{Kind: KindTCP, App: "/usr/local/bin/claude", Claude: true, Domain: "api.anthropic.com", Action: "proxy:main", Result: ResultOK})
	l.Add(Record{Kind: KindTCP, App: "com.apple.Safari", Domain: "www.baidu.com", Action: "direct", Result: ResultOK})
	l.Add(Record{Kind: KindUDP, App: "com.apple.Safari", Domain: "x.example", Action: "block", Result: ResultBlocked})
	l.Add(Record{Kind: KindTCP, Result: ResultRejected, Reason: "gate_closed", Dst: "1.2.3.4:443"})

	cases := []struct {
		name string
		f    Filter
		want int
	}{
		{"全部", Filter{}, 6},
		{"dns", Filter{Kind: KindDNS}, 2},
		{"conn", Filter{Kind: "conn"}, 4},
		{"claude", Filter{Claude: true}, 1},
		{"app 不分大小写", Filter{App: "safari"}, 2},
		{"domain", Filter{Domain: "ANTHROPIC"}, 2},
		{"problem", Filter{Problem: true}, 4}, // SERVFAIL、direct、block、rejected
		{"since", Filter{SinceID: 4}, 2},
		{"limit 取最新", Filter{Limit: 2}, 2},
		{"app_is 正好相等", Filter{AppIs: "com.apple.safari"}, 0},
		{"app_is", Filter{AppIs: "com.apple.Safari"}, 2},
		{"app_is 未识别的", Filter{AppIs: UnknownApp}, 3}, // 两条 DNS 和一条判定前拒的
		{"target 域名", Filter{Target: "api.anthropic.com", Kind: "conn"}, 1},
		{"target 不是包含", Filter{Target: "anthropic.com"}, 0},
		{"target 没域名时是 IP:端口", Filter{Target: "1.2.3.4:443"}, 1},
	}
	for _, c := range cases {
		if got := l.List(c.f); len(got) != c.want {
			t.Errorf("%s：%d 条，应为 %d", c.name, len(got), c.want)
		}
	}
	if got := l.List(Filter{Limit: 1}); got[0].Reason != "gate_closed" {
		t.Error("limit 应当保留最新的")
	}
}

func TestSummary(t *testing.T) {
	l, _ := newTest()
	l.Start(5)
	l.Add(Record{Kind: KindDNS, Domain: "ignored.example"})
	for i := 0; i < 3; i++ {
		l.Add(Record{Kind: KindTCP, App: "com.apple.Safari", Domain: "www.google.com", Action: "proxy:main", Result: ResultOK, Reason: "default"})
	}
	l.Add(Record{Kind: KindTCP, App: "com.apple.Safari", Domain: "www.google.com", Action: "proxy:main", Result: ResultFailed, Reason: "default"})
	l.Add(Record{Kind: KindTCP, App: "claude", Claude: true, Domain: "api.anthropic.com", Action: "proxy:main", Result: ResultOK, Reason: "pinned"})
	l.Add(Record{Kind: KindTCP, Dst: "1.2.3.4:443", Result: ResultRejected, Reason: "gate_closed"})

	apps := l.Summary(Filter{})
	if len(apps) != 3 {
		t.Fatalf("应有 3 个应用：%+v", apps)
	}
	if !apps[0].Claude {
		t.Fatal("Claude 应排在最前")
	}
	s := apps[1]
	if s.App != "com.apple.Safari" || s.Conns != 4 || s.Failed != 1 || s.Actions["proxy:main"] != 4 {
		t.Fatalf("Safari 汇总不对：%+v", s)
	}
	if len(s.Domains) != 1 || s.Domains[0].Count != 4 || len(s.Domains[0].Reasons) != 1 {
		t.Fatalf("Safari 的域名汇总不对：%+v", s.Domains)
	}
	rej := apps[2]
	if rej.Actions[ResultRejected] != 1 || rej.Domains[0].Domain != "1.2.3.4:443" {
		t.Fatalf("判定前就拒的汇总不对：%+v", rej)
	}
	// 汇总的一行用 app_is + target 正好能取回它的那些连接
	for _, a := range apps {
		for _, d := range a.Domains {
			if got := l.List(Filter{AppIs: a.App, Target: d.Domain, Kind: "conn"}); len(got) != d.Count {
				t.Errorf("%s / %s：取回 %d 条，汇总是 %d", a.App, d.Domain, len(got), d.Count)
			}
		}
	}
	if got := l.Summary(Filter{Claude: true}); len(got) != 1 || got[0].Conns != 1 {
		t.Fatalf("只看 Claude：%+v", got)
	}
}

func TestClearKeepsSwitch(t *testing.T) {
	l, _ := newTest()
	l.Start(5)
	l.Add(Record{Kind: KindTCP})
	st := l.Clear()
	if !st.On || st.Count != 0 {
		t.Fatalf("清空后开关不变、条数为 0：%+v", st)
	}
	if id := l.Add(Record{Kind: KindTCP}); id != 2 {
		t.Fatalf("ID 清空后继续递增，得到 %d", id)
	}
}

func TestDNSSummary(t *testing.T) {
	l, _ := newTest()
	l.Start(5)
	l.Add(Record{Kind: KindDNS, Domain: "a.example", QType: "A", RCode: "NOERROR", Answer: "fake"})
	l.Add(Record{Kind: KindDNS, Domain: "a.example", QType: "AAAA", RCode: "NOERROR", Answer: "empty"})
	l.Add(Record{Kind: KindDNS, Domain: "b.example", QType: "A", RCode: "SERVFAIL"})
	l.Add(Record{Kind: KindTCP, App: "x", Domain: "a.example", Action: "proxy:main", Result: ResultOK})

	ds := l.DNSSummary(Filter{Kind: "conn"}) // Kind 被忽略
	if len(ds) != 2 || ds[0].Domain != "a.example" || ds[0].Count != 2 {
		t.Fatalf("DNS 汇总不对：%+v", ds)
	}
	if ds[0].Types["AAAA"] != 1 || ds[0].Answers["fake"] != 1 || ds[1].RCodes["SERVFAIL"] != 1 {
		t.Fatalf("类型、应答码、应答不对：%+v", ds)
	}
	if got := l.DNSSummary(Filter{Problem: true}); len(got) != 1 || got[0].Domain != "b.example" {
		t.Fatalf("只看出错的：%+v", got)
	}
	if got := l.List(Filter{Kind: KindDNS, Target: "a.example"}); len(got) != 2 {
		t.Fatalf("按 target 取回一个域名的 DNS：%d 条", len(got))
	}
	if got := l.Summary(Filter{}); len(got) != 1 || got[0].Conns != 1 {
		t.Fatalf("连接汇总不含 DNS：%+v", got)
	}
}

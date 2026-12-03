package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"claude-abroad/internal/apiclient"
	"claude-abroad/internal/claudecfg"
	"claude-abroad/internal/daemon"
	"claude-abroad/internal/rules"
)

// 别处（另一个客户端）整份替换规则，不带条件头。
func (r *rig) putRulesRaw(yaml string) {
	r.t.Helper()
	cl := &apiclient.Client{Socket: r.d.SocketPath(), Timeout: 10 * time.Second}
	resp, err := cl.Do(context.Background(), "PUT", "/v1/rules", []byte(yaml))
	if err != nil || resp.Code != 200 {
		r.t.Fatalf("别处改规则：%v %d %s", err, resp.Code, resp.Body)
	}
}

func (r *rig) rules() *rules.Config {
	r.t.Helper()
	cl := &apiclient.Client{Socket: r.d.SocketPath(), Timeout: 10 * time.Second}
	resp, err := cl.Do(context.Background(), "GET", "/v1/rules", nil)
	if err != nil {
		r.t.Fatal(err)
	}
	c, err := rules.Parse(resp.Body)
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

// 带其他字段的规则：改一项时别的字段原样保留。
const otherFields = "default: proxy:main\nrules:\n  - {app: com.example.x, action: block}\nlocal_domains: [\"*.corp.example\"]\npinned_extra: [\"keep.example\"]\noffline_allow: [com.example.off]\nblock_udp_443: false\n"

// 补齐一验收 a：四项的查看、添加、删除；只改这一处；重复添加、删除不存在的项不发提交。
func TestCLIRuleLists(t *testing.T) {
	r := newRig(t, rigOpt{})
	r.asOwner()
	r.putRulesRaw(otherFields)
	var puts int
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") {
			puts++
		}
	}
	base := r.rules()
	cases := []struct {
		kind, item string
		get        func(c *rules.Config) []string
		set        func(c *rules.Config)
	}{
		{"local", "intra.example", func(c *rules.Config) []string { return c.LocalDomains }, func(c *rules.Config) { c.LocalDomains = append(c.LocalDomains, "intra.example") }},
		{"pinned", "*.mine.example", func(c *rules.Config) []string { return c.PinnedExtra }, func(c *rules.Config) { c.PinnedExtra = append(c.PinnedExtra, "*.mine.example") }},
		{"offline", "com.example.nas", func(c *rules.Config) []string { return ruleLists["offline"].get(c) }, func(c *rules.Config) { c.OfflineAllow = append(c.OfflineAllow, "com.example.nas") }},
	}
	for _, c := range cases {
		x := r.run("rules", c.kind, "add", c.item)
		if x.code != ExitOK || !strings.Contains(x.out, "已加进") {
			t.Fatalf("%s add：%+v", c.kind, x)
		}
		want := r.rules()
		exp := *base
		exp.Rules = slices.Clone(base.Rules)
		exp.LocalDomains, exp.PinnedExtra, exp.OfflineAllow = slices.Clone(base.LocalDomains), slices.Clone(base.PinnedExtra), slices.Clone(base.OfflineAllow)
		c.set(&exp)
		wb, _ := want.Marshal()
		eb, _ := exp.Marshal()
		if string(wb) != string(eb) {
			t.Fatalf("%s add 应只改这一处：\n%s\n应为：\n%s", c.kind, wb, eb)
		}
		// 查看
		if x := r.run("rules", c.kind, "ls"); x.code != ExitOK || !strings.Contains(x.out, c.item) {
			t.Fatalf("%s ls：%+v", c.kind, x)
		}
		// 重复添加：不提交
		n := puts
		if x := r.run("rules", c.kind, "add", strings.ToUpper(c.item[:1])+c.item[1:]); x.code != ExitOK || !strings.Contains(x.out, "没有改动") || puts != n {
			t.Fatalf("%s 重复添加不应提交：%+v（提交 %d→%d）", c.kind, x, n, puts)
		}
		// 删除
		if x := r.run("rules", c.kind, "rm", c.item); x.code != ExitOK || !strings.Contains(x.out, "已从") {
			t.Fatalf("%s rm：%+v", c.kind, x)
		}
		if slices.Contains(c.get(r.rules()), c.item) {
			t.Fatalf("%s rm 后还在", c.kind)
		}
		gb, _ := r.rules().Marshal()
		bb, _ := base.Marshal()
		if string(gb) != string(bb) {
			t.Fatalf("%s 加了再删应回到原样：\n%s", c.kind, gb)
		}
		// 删除不存在的项：不提交
		n = puts
		if x := r.run("rules", c.kind, "rm", c.item); x.code != ExitOK || !strings.Contains(x.out, "没有改动") || puts != n {
			t.Fatalf("%s 删除不存在的项不应提交：%+v", c.kind, x)
		}
	}
	// UDP 443：开、再开（不提交）、查看、关
	if x := r.run("rules", "udp443", "on"); x.code != ExitOK || !r.rules().BlockUDP443 {
		t.Fatalf("udp443 on：%+v", x)
	}
	n := puts
	if x := r.run("rules", "udp443", "on"); x.code != ExitOK || puts != n {
		t.Fatalf("udp443 本来就开不应提交：%+v", x)
	}
	if x := r.run("rules", "udp443", "show"); !strings.Contains(x.out, "开") {
		t.Fatalf("udp443 show：%+v", x)
	}
	if x := r.run("rules", "udp443", "off"); x.code != ExitOK || r.rules().BlockUDP443 {
		t.Fatalf("udp443 off：%+v", x)
	}
	// 查看置顶域名：内置和追加的分开
	if x := r.run("rules", "pinned", "ls"); !strings.Contains(x.out, "内置") || !strings.Contains(x.out, "claude.ai") || !strings.Contains(x.out, "keep.example") {
		t.Fatalf("pinned ls：%+v", x)
	}
}

// 验收 b：读和写之间别处改了规则：重读重做，保留别人的改动；连续 3 次冲突时报错，规则里没有半截改动。
func TestCLIRulesConflictRetry(t *testing.T) {
	r := newRig(t, rigOpt{})
	r.asOwner()
	r.putRulesRaw(otherFields)
	other := strings.Replace(otherFields, "com.example.x", "com.example.y", 1)
	once := true
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") && once {
			once = false
			r.putRulesRaw(other) // 别处在我们读之后、写之前改了
		}
	}
	if x := r.run("rules", "local", "add", "intra.example"); x.code != ExitOK {
		t.Fatalf("应重读重做后成功：%+v", x)
	}
	c := r.rules()
	if !slices.Contains(c.LocalDomains, "intra.example") || c.Rules[0].App != "com.example.y" {
		t.Fatalf("应保留别人的改动并加上自己的：%+v", c)
	}
	// 一直冲突：3 次后放弃
	r.putRulesRaw(otherFields)
	flip := false
	tries := 0
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") {
			tries++
			flip = !flip
			if flip {
				r.putRulesRaw(other)
			} else {
				r.putRulesRaw(otherFields)
			}
		}
	}
	x := r.run("rules", "local", "add", "never.example")
	if x.code != ExitBusy || tries != RulesRetries || !strings.Contains(x.err, "没有改动") {
		t.Fatalf("连续冲突应在 %d 次后放弃：%+v（试了 %d 次）", RulesRetries, x, tries)
	}
	if slices.Contains(r.rules().LocalDomains, "never.example") {
		t.Fatal("放弃后规则里不应有它的改动")
	}
}

// 验收 c、d：放松不带 sudo 被拒（提示这一次需要 sudo 和后台的原因），带 sudo 通过；收紧不带 sudo 直接通过。后台拒绝的
// 三种原样显示原因；删除内置置顶域名由命令行按状态里的名单拦下，不发提交。
func TestCLIRuleListsAuthAndRejects(t *testing.T) {
	r := newRig(t, rigOpt{})
	r.asOwner()
	r.putRulesRaw(otherFields)
	var puts int
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") {
			puts++
		}
	}
	r.asConsole()
	if x := r.run("rules", "local", "add", "intra.example"); x.code != ExitDenied || !strings.Contains(x.err, "这一次需要 sudo") {
		t.Fatalf("放松不带 sudo 应被拒：%+v", x)
	}
	if x := r.run("rules", "udp443", "on"); x.code != ExitOK {
		t.Fatalf("收紧不带 sudo 应通过：%+v", x)
	}
	if x := r.run("rules", "pinned", "add", "more.example"); x.code != ExitOK {
		t.Fatalf("追加置顶域名是收紧，应通过：%+v", x)
	}
	r.asOwner()
	if x := r.run("rules", "local", "add", "intra.example"); x.code != ExitOK {
		t.Fatalf("带 sudo 应通过：%+v", x)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"rules", "local", "add", "api.anthropic.com"}, "Claude 相关的域名不能走本机网络"},
		{[]string{"rules", "offline", "add", "com.anthropic.claudefordesktop"}, "offline_allow"},
		{[]string{"rules", "local", "add", "bad..example"}, "不是合法的域名"},
	} {
		x := r.run(c.args...)
		if x.code == ExitOK || !strings.Contains(x.err, c.want) {
			t.Fatalf("%v 应原样显示后台的原因 %q：%+v", c.args, c.want, x)
		}
	}
	n := puts
	if x := r.run("rules", "pinned", "rm", "claude.ai"); x.code != ExitDenied || !strings.Contains(x.err, "内置的置顶域名") || puts != n {
		t.Fatalf("删除内置置顶域名应在本地拦下、不提交：%+v", x)
	}
	if x := r.run("rules", "pinned", "rm", "*.anthropic.com"); x.code != ExitDenied || puts != n {
		t.Fatalf("删除内置置顶域名的子域名写法也应拦下：%+v", x)
	}
	if x := r.run("rules", "pinned", "rm", "nothere.example"); x.code != ExitOK || puts != n {
		t.Fatalf("删除不存在的项不报错、不提交：%+v", x)
	}
}

// 验收 k：命令行发出的每一个规则 PUT 都带 If-Match（含按应用设规则、删规则）。
func TestCLIRulesPutsCarryIfMatch(t *testing.T) {
	r := newRig(t, rigOpt{})
	r.asOwner()
	var puts, without int
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") {
			puts++
			if h.Get("If-Match") == "" {
				without++
			}
		}
	}
	for _, args := range [][]string{
		{"app", "set", "com.example.a", "block"}, {"app", "rm", "com.example.a"},
		{"rules", "local", "add", "a.example"}, {"rules", "local", "rm", "a.example"},
		{"rules", "pinned", "add", "b.example"}, {"rules", "pinned", "rm", "b.example"},
		{"rules", "offline", "add", "com.example.c"}, {"rules", "offline", "rm", "com.example.c"},
		{"rules", "udp443", "on"}, {"rules", "udp443", "off"},
	} {
		if x := r.run(args...); x.code != ExitOK {
			t.Fatalf("%v：%+v", args, x)
		}
	}
	if puts != 10 || without != 0 {
		t.Fatalf("每个规则提交都应带 If-Match：提交 %d 次，没带的 %d 次", puts, without)
	}
}

// 补齐二验收 h：status 写出主代理的 UDP 和正在回退的规则；main nodes 每个节点带 UDP 标记。
func TestCLIUDPAndFallbackOutput(t *testing.T) {
	p := stub(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/status":
			fmt.Fprint(w, `{"state":"ENABLED","gate_open":true,"gate":{"open":true},"main_udp":"unavailable",`+
				`"exits":[{"tag":"hk","avail":{"up":false,"reason":"最近一次检查没有通过"},"affected_count":1},`+
				`{"tag":"jp","avail":{"up":false,"reason":"x"}},{"tag":"us","avail":{"up":true},"affected_count":2}]}`)
		case "/v1/main-proxy/sources":
			fmt.Fprint(w, `[{"id":"s1","name":"本地","kind":"local","nodes":[{"id":"n1","name":"东京","type":"trojan","udp":"available"},`+
				`{"id":"n2","name":"大阪","type":"ss","udp":"unavailable"},{"id":"n3","name":"首尔","type":"ss","udp":"unknown"}]}]`)
		}
	})
	x := runSock(p, false, "status")
	if x.code != 0 || !strings.Contains(x.out, "主代理的 UDP：不可用（语音、视频通话") ||
		!strings.Contains(x.out, "分流出口 hk 现在不可用（最近一次检查没有通过）：1 条规则的流量改走主代理") ||
		strings.Contains(x.out, "分流出口 jp") || strings.Contains(x.out, "分流出口 us") {
		t.Fatalf("status：%+v", x)
	}
	x = runSock(p, false, "main", "nodes")
	if !strings.Contains(x.out, "东京  trojan  UDP 可用") || !strings.Contains(x.out, "大阪  ss  UDP 不可用") || !strings.Contains(x.out, "首尔  ss  UDP 还不知道") {
		t.Fatalf("main nodes：%+v", x)
	}
}

// 补齐三验收 j：不分配假地址的名单复用同一套名单代码（带条件头、放松要 sudo、后台拒绝原样显示）；“允许局域网”开关的级别。
func TestCLINoFakeAndLAN(t *testing.T) {
	r := newRig(t, rigOpt{})
	r.asOwner()
	var without int
	r.trace = func(m, p string, h http.Header) {
		if m == "PUT" && strings.HasPrefix(p, "/v1/rules") && h.Get("If-Match") == "" {
			without++
		}
	}
	if x := r.run("rules", "nofake", "add", "nas.home.example"); x.code != ExitOK || !slices.Contains(r.rules().BypassExtra, "nas.home.example") {
		t.Fatalf("add：%+v", x)
	}
	if x := r.run("rules", "nofake", "add", "api.anthropic.com"); x.code == ExitOK || !strings.Contains(x.err, "置顶域名") {
		t.Fatalf("Claude 域名应拒绝并原样显示原因：%+v", x)
	}
	r.asConsole()
	if x := r.run("rules", "nofake", "add", "other.home.example"); x.code != ExitDenied || !strings.Contains(x.err, "这一次需要 sudo") {
		t.Fatalf("追加是放松：%+v", x)
	}
	if x := r.run("rules", "nofake", "rm", "nas.home.example"); x.code != ExitOK || len(r.rules().BypassExtra) != 0 {
		t.Fatalf("删除是收紧，不要 sudo：%+v", x)
	}
	if without != 0 {
		t.Fatal("每个规则提交都应带 If-Match")
	}
	if x := r.run("lan", "off"); x.code != ExitOK || !strings.Contains(x.out, "允许局域网：关") {
		t.Fatalf("关是收紧：%+v", x)
	}
	if x := r.run("lan", "on"); x.code != ExitDenied || !strings.Contains(x.err, "这一次需要 sudo") {
		t.Fatalf("从关到开要 sudo：%+v", x)
	}
	r.asOwner()
	if x := r.run("lan", "on"); x.code != ExitOK {
		t.Fatalf("%+v", x)
	}
	if x := r.run("lan", "show"); !strings.Contains(x.out, "允许局域网：开") {
		t.Fatalf("%+v", x)
	}
}

// 补齐四验收 e、h：check history 倒序、标出变了的项、空时说明；apps 把系统进程单列在后面、共用的带说明。
func TestCLIHistoryAndKinds(t *testing.T) {
	empty := false
	p := stub(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/envcheck/history":
			if empty || r.Method == "DELETE" {
				fmt.Fprint(w, `{"entries":[]}`)
				return
			}
			fmt.Fprint(w, `{"entries":[{"at":"T2","last_seen":"T3","hard":"fail","items":[{"id":"06","result":"fail"},{"id":"01","result":"pass"}]},`+
				`{"at":"T1","last_seen":"T1","hard":"pass","items":[{"id":"06","result":"pass"},{"id":"01","result":"pass"}]}]}`)
		case "/v1/apps":
			fmt.Fprint(w, `{"apps":[{"app":"system:apsd","name":"apsd","conns":2,"kind":"system","shared":"推送服务：所有应用的推送通知都经它"},`+
				`{"app":"com.example.a","name":"A","conns":1,"kind":"app"}]}`)
		}
	})
	x := runSock(p, false, "check", "history")
	lines := strings.Split(strings.TrimSpace(x.out), "\n")
	if x.code != 0 || len(lines) != 2 || !strings.Contains(lines[0], "T2  硬性项：fail（一直到 T3）  变了：06 pass→fail") || strings.Contains(lines[1], "变了") {
		t.Fatalf("check history：%+v", x)
	}
	if x := runSock(p, false, "check", "history", "clear"); x.code != 0 || !strings.Contains(x.out, "已清空") {
		t.Fatalf("clear：%+v", x)
	}
	empty = true
	if x := runSock(p, false, "check", "history"); !strings.Contains(x.out, "还没有环境检测的历史") {
		t.Fatalf("空：%+v", x)
	}
	x = runSock(p, false, "apps")
	ia, is := strings.Index(x.out, "A  应用"), strings.Index(x.out, "系统进程：")
	if ia < 0 || is < ia || !strings.Contains(x.out, "apsd  系统进程  2 个连接") || !strings.Contains(x.out, "推送服务：所有应用的推送通知都经它（改它的规则会同时影响那些应用）") {
		t.Fatalf("apps：%+v", x)
	}
}

// v0.68 验收 i：第四道的开关——查看、打开、关闭；打开时显示后果并要求确认，取消（或不是终端又没有 --yes）则不发请求；
// 不带 sudo 时本地拒绝（打开和关闭都是）；没打开管控时显示“未启用”。
func TestCLIClaudeProxy(t *testing.T) {
	r := newRig(t, rigOpt{cproxy: true})
	r.asOwner()
	if x := r.run("claude-proxy", "show"); x.code != ExitOK || !strings.Contains(x.out, "未开启") || !strings.Contains(x.out, "sudo abroad claude-proxy on") {
		t.Fatalf("默认关：%+v", x)
	}
	// 不带 sudo：本地拒绝，不发请求
	r.asConsole()
	for _, w := range []string{"on", "off"} {
		if x := r.runWith(in{tty: true, stdin: "yes\n"}, "claude-proxy", w); x.code != ExitDenied || x.reqs != 0 || !strings.Contains(x.err, "敏感操作") {
			t.Fatalf("%s 不带 sudo 应本地拒绝：%+v", w, x)
		}
	}
	r.asOwner()
	// 取消：打印后果，不发请求
	// v0.75：不带 --all 只监听，后果是另一份
	x := r.runWith(in{tty: true, stdin: "no\n"}, "claude-proxy", "on")
	if x.code != ExitConfirm || x.reqs != 0 || !strings.Contains(x.out, daemon.ClaudeProxyListenConsequences[0]) {
		t.Fatalf("只监听的后果：%+v", x)
	}
	if x := r.run("claude-proxy", "on", "--bad"); x.code != ExitUsage || x.reqs != 0 {
		t.Fatalf("on 只认 --all：%+v", x)
	}
	x = r.runWith(in{tty: true, stdin: "no\n"}, "claude-proxy", "on", "--all")
	if x.code != ExitConfirm || x.reqs != 0 || !strings.Contains(x.err, "没有确认") {
		t.Fatalf("取消不应发请求：%+v", x)
	}
	for _, c := range daemon.ClaudeProxyConsequences {
		if !strings.Contains(x.out, c) {
			t.Fatalf("应打印后果“%s”：%s", c, x.out)
		}
	}
	for _, must := range []string{"所有 Claude Code", "已启用", "别的代理线路", "关掉开关", "卸载"} {
		if !strings.Contains(x.out, must) {
			t.Fatalf("后果里应有“%s”：%s", must, x.out)
		}
	}
	if x := r.run("claude-proxy", "on"); x.code != ExitConfirm || x.reqs != 0 {
		t.Fatalf("不是终端又没有 --yes 时不应发请求：%+v", x)
	}
	// 只监听：不写分片
	if x := r.runWith(in{tty: true, stdin: "yes\n"}, "claude-proxy", "on"); x.code != ExitOK || !strings.Contains(x.out, "只监听") {
		t.Fatalf("只监听：%+v", x)
	}
	if _, err := os.Stat(filepath.Join(r.cs.Dir, claudecfg.FileName)); !os.IsNotExist(err) {
		t.Fatal("只监听不应写分片")
	}
	// 确认后打开（管所有）
	if x := r.runWith(in{tty: true, stdin: "yes\n"}, "claude-proxy", "on", "--all"); x.code != ExitOK || !strings.Contains(x.out, "已打开") {
		t.Fatalf("打开：%+v", x)
	}
	if _, err := os.Stat(filepath.Join(r.cs.Dir, claudecfg.FileName)); err != nil {
		t.Fatal("打开后应写入分片")
	}
	if x := r.run("claude-proxy", "show"); !strings.Contains(x.out, "已打开") {
		t.Fatalf("%+v", x)
	}
	if x := r.run("--yes", "claude-proxy", "off"); x.code != ExitOK || !strings.Contains(x.out, "未开启") {
		t.Fatalf("关闭：%+v", x)
	}
	if _, err := os.Stat(filepath.Join(r.cs.Dir, claudecfg.FileName)); !os.IsNotExist(err) {
		t.Fatal("关闭后分片应删掉")
	}
	// 别的托管设置定义了代理变量：打开被拒，原样显示文件和变量
	_ = os.MkdirAll(r.cs.Dir, 0o755)
	_ = os.WriteFile(filepath.Join(r.cs.Dir, "corp.json"), []byte(`{"env":{"HTTPS_PROXY":"http://p.example:1"}}`), 0o644)
	if x := r.run("--yes", "claude-proxy", "on", "--all"); x.code != ExitFail || !strings.Contains(x.err, "corp.json 的 HTTPS_PROXY") {
		t.Fatalf("冲突时应拒绝：%+v", x)
	}
	// 没打开管控
	r2 := newRig(t, rigOpt{})
	if x := r2.run("claude-proxy", "show"); x.code != ExitOK || !strings.Contains(x.out, "未启用") {
		t.Fatalf("没打开管控：%+v", x)
	}
}

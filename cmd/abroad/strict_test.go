package main

import (
	"strings"
	"testing"

	"claude-abroad/internal/daemon"
)

// v0.76：严格管控——默认关；打开要确认两次（yes、再原样输入一句话），任何一次没对上都不发请求；--yes 跳过；
// 不带 sudo 本地拒绝；关闭只要 sudo。
func TestCLIStrict(t *testing.T) {
	r := newRig(t, rigOpt{prep: true, strictOff: true})
	r.asOwner()
	if x := r.run("strict", "show"); x.code != ExitOK || !strings.Contains(x.out, daemon.StrictControlOffNote) {
		t.Fatalf("默认关：%+v", x)
	}
	r.asConsole()
	for _, w := range []string{"on", "off"} {
		if x := r.runWith(in{tty: true, stdin: "yes\n" + StrictControlPhrase + "\n"}, "strict", w); x.code != ExitDenied || x.reqs != 0 {
			t.Fatalf("%s 不带 sudo 应本地拒绝：%+v", w, x)
		}
	}
	r.asOwner()
	x := r.runWith(in{tty: true, stdin: "no\n"}, "strict", "on")
	if x.code != ExitConfirm || x.reqs != 0 {
		t.Fatalf("第一次没确认：%+v", x)
	}
	for _, c := range daemon.StrictControlConsequences {
		if !strings.Contains(x.out, c) {
			t.Fatalf("应打印后果“%s”：%s", c, x.out)
		}
	}
	if x := r.runWith(in{tty: true, stdin: "yes\n随便\n"}, "strict", "on"); x.code != ExitConfirm || x.reqs != 0 || !strings.Contains(x.err, "第二次确认") {
		t.Fatalf("第二次没对上：%+v", x)
	}
	if x := r.run("strict", "on"); x.code != ExitConfirm || x.reqs != 0 {
		t.Fatalf("不是终端又没有 --yes：%+v", x)
	}
	if x := r.runWith(in{tty: true, stdin: "yes\n" + StrictControlPhrase + "\n"}, "strict", "on"); x.code != ExitOK || !strings.Contains(x.out, "已打开") {
		t.Fatalf("两次都确认：%+v", x)
	}
	if x := r.run("--yes", "strict", "off"); x.code != ExitOK || !strings.Contains(x.out, daemon.StrictControlOffNote) {
		t.Fatalf("关闭：%+v", x)
	}
	if x := r.run("--yes", "strict", "on"); x.code != ExitOK || !strings.Contains(x.out, "已打开") {
		t.Fatalf("--yes：%+v", x)
	}
	r2 := newRig(t, rigOpt{})
	if x := r2.run("strict", "show"); x.code != ExitOK || !strings.Contains(x.out, daemon.LaunchControlOffNote) {
		t.Fatalf("没打开管控：%+v", x)
	}
}

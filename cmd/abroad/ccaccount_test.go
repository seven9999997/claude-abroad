package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"claude-abroad/internal/ccaccounts"
)

type ccRun struct {
	argv, env []string
	rc        int
	err       error
}

// ccCLI 跑一次 abroad（cc-account 不连后台：client 指向不存在的 socket，连了就会失败）。
func ccCLI(t *testing.T, d *ccDeps, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	a := &app{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, ccDeps: d, isAdmin: func() bool { return false },
		isTerminal: func() bool { return false }}
	code := a.run(append([]string{"--socket", filepath.Join(t.TempDir(), "none.sock")}, args...))
	return code, out.String(), errb.String()
}

func TestCCAccountCLI(t *testing.T) {
	home := t.TempDir()
	var last ccRun
	d := &ccDeps{home: home, environ: []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/elsewhere"}, run: func(argv, env []string) (int, error) {
		last.argv, last.env = argv, env
		return last.rc, last.err
	}}
	_ = os.MkdirAll(filepath.Join(home, ".claude"), 0o700)
	_ = os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{}`), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"me@example.com"}}`), 0o600)

	code, out, errs := ccCLI(t, d, "cc-account", "add", "caibao", "--copy-from", "default", "--note", "经 caibao 用")
	if code != ExitOK || !strings.Contains(out, "已添加账号 caibao") || !strings.Contains(out, "settings.json") {
		t.Fatalf("add：%d %q %q", code, out, errs)
	}
	dir := filepath.Join(home, ".claude-caibao")

	code, out, _ = ccCLI(t, d, "--json", "cc-account", "ls")
	var v struct{ Accounts []ccView }
	if code != ExitOK || json.Unmarshal([]byte(out), &v) != nil || len(v.Accounts) != 2 {
		t.Fatalf("ls --json：%d %q", code, out)
	}
	if !v.Accounts[0].Default || v.Accounts[0].Email != "me@example.com" || v.Accounts[0].ConfigDir != filepath.Join(home, ".claude") {
		t.Fatalf("默认账号：%+v", v.Accounts[0])
	}
	if v.Accounts[1].Dir != dir || v.Accounts[1].Note != "经 caibao 用" || v.Accounts[1].Email != "" || !strings.HasPrefix(v.Accounts[1].Launch, "CLAUDE_CONFIG_DIR=") {
		t.Fatalf("caibao：%+v", v.Accounts[1])
	}
	code, out, _ = ccCLI(t, d, "cc-account", "ls")
	if code != ExitOK || !strings.Contains(out, "default（默认）") || !strings.Contains(out, "已登录：me@example.com") || !strings.Contains(out, "还没登录") {
		t.Fatalf("ls：%q", out)
	}

	code, out, _ = ccCLI(t, d, "cc-account", "env", "caibao")
	if code != ExitOK || out != "export CLAUDE_CONFIG_DIR="+ccaccounts.ShellQuote(dir)+"\n" {
		t.Fatalf("env：%q", out)
	}
	code, out, _ = ccCLI(t, d, "cc-account", "env", "default")
	if code != ExitOK || out != "unset CLAUDE_CONFIG_DIR\n" {
		t.Fatalf("env default：%q", out)
	}

	// run：-- 之后的参数原样传过去（--json、--yes 不被当成全局选项），退出码照传，环境里换成账号的目录。
	last.rc = 7
	code, _, errs = ccCLI(t, d, "cc-account", "run", "CAIBAO", "--", "caibaoai", "run", "--json", "--yes")
	if code != 7 || !reflect.DeepEqual(last.argv, []string{"caibaoai", "run", "--json", "--yes"}) {
		t.Fatalf("run：%d %v %q", code, last.argv, errs)
	}
	if got := strings.Join(last.env, "\n"); !strings.Contains(got, "CLAUDE_CONFIG_DIR="+dir) || strings.Contains(got, "/elsewhere") {
		t.Fatalf("run 的环境：%v", last.env)
	}
	last.rc = 0
	if code, _, _ = ccCLI(t, d, "cc-account", "run", "default", "--", "other-tool", "run", "claude"); code != 0 || strings.Contains(strings.Join(last.env, "\n"), "CLAUDE_CONFIG_DIR") {
		t.Fatalf("默认账号去掉变量：%v", last.env)
	}
	// 不带命令：执行记录的启动命令（caibao 没记录 → claude；默认账号记录了 wrapper run claude → 按空白拆开）。
	if code, _, errs = ccCLI(t, d, "cc-account", "run", "caibao"); code != 0 || !reflect.DeepEqual(last.argv, []string{"claude"}) ||
		!strings.Contains(strings.Join(last.env, "\n"), "CLAUDE_CONFIG_DIR="+dir) {
		t.Fatalf("run 不带命令：%d %v %q", code, last.argv, errs)
	}
	f, _ := ccaccounts.Store{Home: home}.Load()
	f.DefaultCommand = "wrapper  run claude"
	if err := (ccaccounts.Store{Home: home}).Save(f); err != nil {
		t.Fatal(err)
	}
	if code, _, _ = ccCLI(t, d, "cc-account", "run", "default"); code != 0 || !reflect.DeepEqual(last.argv, []string{"wrapper", "run", "claude"}) ||
		strings.Contains(strings.Join(last.env, "\n"), "CLAUDE_CONFIG_DIR") {
		t.Fatalf("默认账号记录的命令：%v %v", last.argv, last.env)
	}
	last.err = errors.New("找不到")
	if code, _, errs = ccCLI(t, d, "cc-account", "run", "caibao", "--", "nope"); code != ExitFail || !strings.Contains(errs, "检查命令名和 PATH") {
		t.Fatalf("命令起不来：%d %q", code, errs)
	}
	last.err = nil

	// 盖过登录的变量：拒绝，不执行。
	last.argv = nil
	d2 := *d
	d2.environ = append([]string{"ANTHROPIC_API_KEY=sk-x"}, d.environ...)
	if code, _, errs = ccCLI(t, &d2, "cc-account", "run", "caibao", "--", "claude"); code != ExitFail || last.argv != nil || !strings.Contains(errs, "ANTHROPIC_API_KEY") || strings.Contains(errs, "sk-x") {
		t.Fatalf("拒绝：%d %v %q", code, last.argv, errs)
	}

	for _, bad := range [][]string{
		{"cc-account", "run", "caibao", "claude"},
		{"cc-account", "run", "caibao", "--"},
		{"cc-account", "run"},
		{"cc-account", "run", "caibao", "x", "claude"},
		{"cc-account", "add"},
		{"cc-account", "add", "a", "b"},
		{"cc-account", "add", "a", "--dir"},
		{"cc-account", "env"},
		{"cc-account", "rm"},
		{"cc-account", "ls", "x"},
	} {
		if code, _, _ := ccCLI(t, d, bad...); code != ExitUsage {
			t.Errorf("%v：退出码 %d", bad, code)
		}
	}
	if code, _, errs = ccCLI(t, d, "cc-account", "env", "nobody"); code != ExitFail || !strings.Contains(errs, "没有叫 nobody") {
		t.Fatalf("没有的账号：%q", errs)
	}

	if code, out, _ = ccCLI(t, d, "cc-account", "note", "caibao", "新", "备注"); code != ExitOK || !strings.Contains(out, "已更新") {
		t.Fatalf("note：%q", out)
	}
	code, out, _ = ccCLI(t, d, "cc-account", "rm", "caibao")
	if code != ExitOK || !strings.Contains(out, "没有删") {
		t.Fatalf("rm：%q", out)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("rm 不删数据目录")
	}
	if code, _, errs = ccCLI(t, d, "cc-account", "rm", "default"); code != ExitFail || !strings.Contains(errs, "删不掉") {
		t.Fatalf("删默认账号：%q", errs)
	}
}

// cc-account 一律拒绝以 root 运行（sudo abroad cc-account run 会以 root 执行别的程序、在家目录里留下 root 的文件）。
func TestCCAccountRefusesRoot(t *testing.T) {
	home := t.TempDir()
	ran := false
	d := &ccDeps{root: true, home: home, run: func(argv, env []string) (int, error) { ran = true; return 0, nil }}
	for _, args := range [][]string{{"cc-account", "ls"}, {"cc-account", "add", "x"}, {"cc-account", "run", "default", "--", "claude"}, {"cc-account", "env", "default"}} {
		code, _, errs := ccCLI(t, d, args...)
		if code != ExitDenied || !strings.Contains(errs, "不能以 root 运行") {
			t.Errorf("%v：%d %q", args, code, errs)
		}
	}
	if ran {
		t.Fatal("root 时执行了命令")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude-x")); err == nil {
		t.Fatal("root 时建了目录")
	}
	// 例外只给 ccaccount.go：别的文件仍然不能引入 os/exec。
	src, _ := os.ReadFile("rules_test.go")
	if !strings.Contains(string(src), `if f == "ccaccount.go" && (path == "os/exec" || path == "claude-abroad/internal/ccaccounts")`) {
		t.Fatal("源码检查的例外应只给 ccaccount.go")
	}
}

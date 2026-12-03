package ccaccounts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"claude-abroad/internal/srccheck"
)

// 本包不联网、不执行外部命令（按账号执行命令在 cmd/abroad）。
func TestSource(t *testing.T) {
	srccheck.NoDial(t, ".", nil)
	srccheck.NoExec(t, ".")
}

func newStore(t *testing.T) Store {
	t.Helper()
	home := t.TempDir()
	return Store{Home: home}
}

var now = time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)

// 和应用共用的样例：Go 能原样读出、写回后字段一样。
func TestSharedFixture(t *testing.T) {
	p := filepath.Join("..", "..", "testdata", "ccaccounts", "accounts-v1.json")
	f, err := Store{Path: p}.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []Account{
		{Name: "caibao", Dir: "/Users/alice/.claude-caibao", Note: "经 caibao 用", Created: "2026-12-02T08:00:00Z", Command: "caibaoai run"},
		{Name: "Work_2", Dir: "/Volumes/Data/claude/work2", Created: "2026-12-02T09:30:00Z"},
	}
	if !reflect.DeepEqual(f.Accounts, want) {
		t.Fatalf("读出 %+v", f.Accounts)
	}
	if f.ProxyBackups["caibao"]["HTTPS_PROXY"] != "http://127.0.0.1:7890" {
		t.Fatalf("proxy_backups：%v", f.ProxyBackups)
	}
	if f.DefaultCommand != "claude --continue" {
		t.Fatalf("default_command：%q", f.DefaultCommand)
	}
	out := Store{Path: filepath.Join(t.TempDir(), "a.json")}
	if err := out.Save(f); err != nil {
		t.Fatal(err)
	}
	g, err := out.Load()
	if err != nil || !reflect.DeepEqual(g, f) {
		t.Fatalf("写回再读：%+v %v", g, err)
	}
	if a, ok := f.Find("WORK_2"); !ok || a.Dir != "/Volumes/Data/claude/work2" {
		t.Fatal("按名字找不分大小写")
	}
	if a, ok := f.Find("default"); !ok || !a.IsDefault() {
		t.Fatal("default 是默认账号")
	}
	all := f.All()
	if all[0].Name != DefaultName || all[1].Name != "caibao" || all[2].Name != "Work_2" {
		t.Fatalf("All 的顺序：%+v", all)
	}
}

func TestLoadMissingAndBad(t *testing.T) {
	s := newStore(t)
	f, err := s.Load()
	if err != nil || len(f.Accounts) != 0 || f.Version != Version {
		t.Fatalf("没有文件时是空记录：%+v %v", f, err)
	}
	p := filepath.Join(s.Home, StoreRel)
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	_ = os.WriteFile(p, []byte("{"), 0o600)
	if _, err := s.Load(); err == nil || !strings.Contains(err.Error(), "不是有效的 JSON") {
		t.Fatalf("坏文件：%v", err)
	}
	_ = os.WriteFile(p, []byte(`{"version":2,"accounts":[]}`), 0o600)
	if _, err := s.Load(); err == nil || !strings.Contains(err.Error(), "格式版本是 2") {
		t.Fatalf("新格式：%v", err)
	}
}

func TestAddDefaultDirAndPerms(t *testing.T) {
	s := newStore(t)
	r, err := s.Add(AddOptions{Name: "caibao", Note: " 经 caibao 用 ", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(s.Home, ".claude-caibao")
	if r.Account.Dir != want || !r.Created || r.Account.Note != "经 caibao 用" || r.Account.Created != "2026-12-02T08:00:00Z" {
		t.Fatalf("结果 %+v", r)
	}
	fi, err := os.Stat(want)
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("目录权限：%v %v", fi.Mode(), err)
	}
	fi, err = os.Stat(filepath.Join(s.Home, StoreRel))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("记录文件权限：%v %v", fi.Mode(), err)
	}
	fi, _ = os.Stat(filepath.Dir(filepath.Join(s.Home, StoreRel)))
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("记录目录权限：%v", fi.Mode())
	}
	// ~ 开头的自定义目录；已存在的空目录可以用。
	custom := filepath.Join(s.Home, "data", "work")
	_ = os.MkdirAll(custom, 0o755)
	r, err = s.Add(AddOptions{Name: "work", Dir: "~/data/work", Now: now})
	if err != nil || r.Account.Dir != custom || r.Created {
		t.Fatalf("自定义目录：%+v %v", r, err)
	}
	f, _ := s.Load()
	if len(f.Accounts) != 2 {
		t.Fatalf("记录：%+v", f.Accounts)
	}
}

func TestAddRejects(t *testing.T) {
	s := newStore(t)
	if _, err := s.Add(AddOptions{Name: "caibao"}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.Home, "link")
	_ = os.Symlink(t.TempDir(), link)
	file := filepath.Join(s.Home, "file")
	_ = os.WriteFile(file, nil, 0o600)
	cases := []struct {
		o    AddOptions
		want string
	}{
		{AddOptions{Name: "bad name"}, "名字只能是"},
		{AddOptions{Name: strings.Repeat("a", 33)}, "名字只能是"},
		{AddOptions{Name: "Default"}, "默认账号的名字"},
		{AddOptions{Name: "CAIBAO"}, "已经有叫"},
		{AddOptions{Name: "x", Dir: "relative/dir"}, "绝对路径"},
		{AddOptions{Name: "x", Dir: "~/.claude"}, "~/.claude"},
		{AddOptions{Name: "x", Dir: "~/.claude/sub"}, "~/.claude"},
		{AddOptions{Name: "x", Dir: "~"}, "家目录"},
		{AddOptions{Name: "x", Dir: "/"}, "家目录"},
		{AddOptions{Name: "x", Dir: "~/.claude-caibao"}, "账号 caibao"},
		{AddOptions{Name: "x", Dir: "~/.claude-caibao/inner"}, "账号 caibao"},
		{AddOptions{Name: "x", Dir: link}, "符号链接"},
		{AddOptions{Name: "x", Dir: filepath.Join(link, "sub")}, "符号链接"},
		{AddOptions{Name: "x", Dir: file}, "不是目录"},
		{AddOptions{Name: "x", CopyFrom: "nobody"}, "没有叫 nobody"},
	}
	for _, c := range cases {
		_, err := s.Add(c.o)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v：%v，想要含 %q", c.o, err, c.want)
		}
	}
	// 拒绝时什么都不改：没有多出账号，也没有建目录。
	f, _ := s.Load()
	if len(f.Accounts) != 1 {
		t.Fatalf("拒绝后记录变了：%+v", f.Accounts)
	}
	if _, err := os.Stat(filepath.Join(s.Home, ".claude-x")); err == nil {
		t.Fatal("拒绝时不该建目录")
	}
}

func TestCopyConfig(t *testing.T) {
	s := newStore(t)
	def := filepath.Join(s.Home, ".claude")
	write := func(p, body string) {
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(def, "settings.json"), `{"model":"opus"}`)
	write(filepath.Join(def, "CLAUDE.md"), "记忆")
	write(filepath.Join(def, "skills", "a", "SKILL.md"), "技能")
	write(filepath.Join(def, ".credentials.json"), "秘密")
	write(filepath.Join(def, "history.jsonl"), "历史")
	write(filepath.Join(def, "projects", "p", "x.jsonl"), "会话")
	write(filepath.Join(s.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"a@example.com"}}`)
	_ = os.Symlink(filepath.Join(def, "CLAUDE.md"), filepath.Join(def, "keybindings.json"))
	_ = os.Symlink("/etc", filepath.Join(def, "skills", "evil"))

	// 目标已有的不覆盖。
	target := filepath.Join(s.Home, ".claude-caibao")
	write(filepath.Join(target, "CLAUDE.md"), "自己的")
	r, err := s.Add(AddOptions{Name: "caibao", CopyFrom: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Copied, []string{"settings.json", "skills"}) {
		t.Fatalf("复制了 %v", r.Copied)
	}
	if b, _ := os.ReadFile(filepath.Join(target, "CLAUDE.md")); string(b) != "自己的" {
		t.Fatal("覆盖了目标已有的文件")
	}
	if b, _ := os.ReadFile(filepath.Join(target, "skills", "a", "SKILL.md")); string(b) != "技能" {
		t.Fatal("目录没复制全")
	}
	for _, p := range []string{".credentials.json", "history.jsonl", "projects", ".claude.json", "keybindings.json", "skills/evil"} {
		if _, err := os.Lstat(filepath.Join(target, p)); err == nil {
			t.Errorf("不该复制 %s", p)
		}
	}
	fi, _ := os.Stat(filepath.Join(target, "settings.json"))
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("复制的文件只给属主：%v", fi.Mode())
	}
	if LoginEmail(s.Home, DefaultAccount()) != "a@example.com" || LoginEmail(s.Home, r.Account) != "" {
		t.Fatal("登录状态只读各自的 .claude.json")
	}
	// 从别的账号复制。
	r2, err := s.Add(AddOptions{Name: "c2", CopyFrom: "caibao"})
	if err != nil || !reflect.DeepEqual(r2.Copied, []string{"settings.json", "CLAUDE.md", "skills"}) {
		t.Fatalf("从 caibao 复制：%+v %v", r2.Copied, err)
	}
}

func TestRemoveAndNote(t *testing.T) {
	s := newStore(t)
	r, _ := s.Add(AddOptions{Name: "caibao"})
	if _, err := s.SetNote("CAIBAO", "新备注"); err != nil {
		t.Fatal(err)
	}
	f, _ := s.Load()
	if f.Accounts[0].Note != "新备注" {
		t.Fatal("备注没改")
	}
	if _, err := s.SetNote("default", "x"); err == nil {
		t.Fatal("默认账号没有备注")
	}
	if _, err := s.Remove("default"); err == nil || !strings.Contains(err.Error(), "删不掉") {
		t.Fatalf("默认账号：%v", err)
	}
	if _, err := s.Remove("nobody"); err == nil {
		t.Fatal("没有的账号")
	}
	a, err := s.Remove("caibao")
	if err != nil || a.Dir != r.Account.Dir {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.Account.Dir); err != nil {
		t.Fatal("删除账号不删数据目录")
	}
	f, _ = s.Load()
	if len(f.Accounts) != 0 {
		t.Fatal("记录没删")
	}
}

func TestEnvHelpers(t *testing.T) {
	acc := Account{Name: "w", Dir: "/tmp/it's here"}
	env := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/old", "ANTHROPIC_API_KEY=", "CLAUDE_CODE_OAUTH_TOKEN=x", "ANTHROPIC_PROFILE=p"}
	if got := Blocking(env); !reflect.DeepEqual(got, []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_PROFILE"}) {
		t.Fatalf("空值不算：%v", got)
	}
	if got := RunEnv(env, acc); got[len(got)-1] != "CLAUDE_CONFIG_DIR=/tmp/it's here" || strings.Contains(strings.Join(got, "\n"), "/old") {
		t.Fatalf("RunEnv：%v", got)
	}
	if got := RunEnv(env, DefaultAccount()); strings.Contains(strings.Join(got, "\n"), "CLAUDE_CONFIG_DIR") {
		t.Fatalf("默认账号去掉变量：%v", got)
	}
	if EnvLine(acc) != `export CLAUDE_CONFIG_DIR='/tmp/it'\''s here'` || EnvLine(DefaultAccount()) != "unset CLAUDE_CONFIG_DIR" {
		t.Fatal(EnvLine(acc))
	}
	if LaunchCommand(acc, "claude") != `CLAUDE_CONFIG_DIR='/tmp/it'\''s here' claude` || LaunchCommand(DefaultAccount(), "other-tool run claude") != "other-tool run claude" {
		t.Fatal(LaunchCommand(acc, "claude"))
	}
	f := File{DefaultCommand: "other-tool run claude"}
	if f.CommandFor(DefaultAccount()) != "other-tool run claude" || f.CommandFor(Account{Name: "a", Dir: "/x", Command: "caibaoai run"}) != "caibaoai run" ||
		f.CommandFor(Account{Name: "b", Dir: "/y"}) != "claude" {
		t.Fatal("CommandFor")
	}
}

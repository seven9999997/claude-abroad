package main

// Claude Code 多账号（设计 10.5、11.3 的 v0.74）：abroad cc-account …。这一组不经过后台服务（不连 socket、不需要 sudo），
// 以当前用户读写自己的账号记录；run 设好 CLAUDE_CONFIG_DIR 后执行给出的命令，退出码照传。

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"claude-abroad/internal/ccaccounts"
)

// ccDeps 是 cc-account 用到的本机环境（测试注入）。
type ccDeps struct {
	root    bool // 以 root 身份运行（一律拒绝）
	home    string
	environ []string
	// run 执行命令（argv[0] 按 PATH 查找），返回退出码；命令起不来时返回错误。
	run func(argv, env []string) (int, error)
}

func (a *app) cc() (ccDeps, error) {
	if a.ccDeps != nil {
		return *a.ccDeps, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ccDeps{}, errors.New("取不到当前用户的家目录：检查 HOME 环境变量后重试")
	}
	return ccDeps{root: os.Geteuid() == 0, home: home, environ: os.Environ(), run: execRun}, nil
}

// execRun 执行命令，标准输入输出直接接给它。
func execRun(argv, env []string) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return 0, err
	}
	c := exec.Command(path, argv[1:]...)
	c.Env = env
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = c.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return code, nil
		}
		return 1, nil // 被信号结束
	}
	if err != nil {
		return 0, err
	}
	return 0, nil
}

func ccStore(a *app) (ccaccounts.Store, ccDeps, int) {
	d, err := a.cc()
	if err != nil {
		fmt.Fprintln(a.stderr, err)
		return ccaccounts.Store{}, d, ExitFail
	}
	// 账号是当前用户自己的文件：root 读写会把文件变成 root 的，run 会以 root 执行别的程序。
	if d.root {
		fmt.Fprintln(a.stderr, "cc-account 失败：不能以 root 运行（不要加 sudo）。去掉 sudo 后用自己的身份重试。")
		return ccaccounts.Store{}, d, ExitDenied
	}
	return ccaccounts.Store{Home: d.home}, d, ExitOK
}

func ccFail(a *app, err error) int {
	fmt.Fprintln(a.stderr, err)
	return ExitFail
}

// ccView 是 ls --json 的一项。
type ccView struct {
	Name      string `json:"name"`
	Default   bool   `json:"default"`
	Dir       string `json:"dir"`        // 记录里的目录（默认账号为空）
	ConfigDir string `json:"config_dir"` // 实际的配置目录
	Note      string `json:"note,omitempty"`
	Created   string `json:"created,omitempty"`
	Email     string `json:"email,omitempty"` // 登录的邮箱（没登录为空）
	Launch    string `json:"launch"`
}

// cmdCCList 是 abroad cc-account ls。
func cmdCCList(a *app, args []string) int {
	if len(args) > 0 {
		return usageErr(a, "cc-account ls 不接受参数")
	}
	s, d, code := ccStore(a)
	if code != ExitOK {
		return code
	}
	f, err := s.Load()
	if err != nil {
		return ccFail(a, err)
	}
	var views []ccView
	for _, acc := range f.All() {
		views = append(views, ccView{Name: acc.Name, Default: acc.IsDefault(), Dir: acc.Dir, ConfigDir: ccaccounts.ConfigDir(d.home, acc),
			Note: acc.Note, Created: acc.Created, Email: ccaccounts.LoginEmail(d.home, acc), Launch: ccaccounts.LaunchCommand(acc, f.CommandFor(acc))})
	}
	if a.json {
		b, _ := json.Marshal(map[string]any{"accounts": views})
		fmt.Fprintln(a.stdout, string(b))
		return ExitOK
	}
	for _, v := range views {
		name := v.Name
		if v.Default {
			name += "（默认）"
		}
		login := "还没登录"
		if v.Email != "" {
			login = "已登录：" + v.Email
		}
		fmt.Fprintf(a.stdout, "%s  %s  %s\n", name, v.ConfigDir, login)
		if v.Note != "" {
			fmt.Fprintf(a.stdout, "    备注：%s\n", v.Note)
		}
		fmt.Fprintf(a.stdout, "    启动：%s\n", v.Launch)
	}
	return ExitOK
}

// cmdCCAdd 是 abroad cc-account add <名字> [--dir <路径>] [--copy-from <名字>|default] [--note <备注>]。
func cmdCCAdd(a *app, args []string) int {
	var o ccaccounts.AddOptions
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dir", "--copy-from", "--note":
			if i+1 >= len(args) {
				return usageErr(a, args[i]+" 后面要跟值")
			}
			v := args[i+1]
			switch args[i] {
			case "--dir":
				o.Dir = v
			case "--copy-from":
				o.CopyFrom = v
			case "--note":
				o.Note = v
			}
			i++
		default:
			if strings.HasPrefix(args[i], "-") || o.Name != "" {
				return usageErr(a, "用法：abroad cc-account add <名字> [--dir <路径>] [--copy-from <名字>|default] [--note <备注>]")
			}
			o.Name = args[i]
		}
	}
	if o.Name == "" {
		return usageErr(a, "用法：abroad cc-account add <名字> [--dir <路径>] [--copy-from <名字>|default] [--note <备注>]")
	}
	s, _, code := ccStore(a)
	if code != ExitOK {
		return code
	}
	r, err := s.Add(o)
	if err != nil {
		return ccFail(a, err)
	}
	if a.json {
		b, _ := json.Marshal(map[string]any{"account": r.Account, "created_dir": r.Created, "copied": r.Copied})
		fmt.Fprintln(a.stdout, string(b))
		return ExitOK
	}
	fmt.Fprintf(a.stdout, "已添加账号 %s，数据目录 %s", r.Account.Name, r.Account.Dir)
	if !r.Created {
		fmt.Fprint(a.stdout, "（用已有的目录）")
	}
	fmt.Fprintln(a.stdout)
	if len(r.Copied) > 0 {
		fmt.Fprintf(a.stdout, "从 %s 复制了：%s（登录、历史没有复制）\n", o.CopyFrom, strings.Join(r.Copied, "、"))
	}
	fmt.Fprintf(a.stdout, "第一次用要先登录：%s，然后执行 /login\n", ccaccounts.LaunchCommand(r.Account, ccaccounts.DefaultCommand))
	fmt.Fprintf(a.stdout, "套在别的工具前面：abroad cc-account run %s -- <命令>\n", r.Account.Name)
	return ExitOK
}

// cmdCCNote 是 abroad cc-account note <名字> <备注>。
func cmdCCNote(a *app, args []string) int {
	if len(args) < 1 {
		return usageErr(a, "用法：abroad cc-account note <名字> <备注>（备注留空就清掉）")
	}
	s, _, code := ccStore(a)
	if code != ExitOK {
		return code
	}
	acc, err := s.SetNote(args[0], strings.Join(args[1:], " "))
	if err != nil {
		return ccFail(a, err)
	}
	fmt.Fprintf(a.stdout, "已更新 %s 的备注\n", acc.Name)
	return ExitOK
}

// cmdCCRemove 是 abroad cc-account rm <名字>：只删记录，不删数据目录。
func cmdCCRemove(a *app, args []string) int {
	if len(args) != 1 {
		return usageErr(a, "用法：abroad cc-account rm <名字>")
	}
	s, _, code := ccStore(a)
	if code != ExitOK {
		return code
	}
	acc, err := s.Remove(args[0])
	if err != nil {
		return ccFail(a, err)
	}
	fmt.Fprintf(a.stdout, "已删除账号 %s 的记录。数据目录 %s 没有删（里面有登录和历史），不要了请自己删除。\n", acc.Name, acc.Dir)
	return ExitOK
}

func ccFind(a *app, name string) (ccaccounts.Account, ccDeps, int) {
	acc, _, d, code := ccFindFile(a, name)
	return acc, d, code
}

// ccFindFile 同 ccFind，另外返回整份账号记录（取记录的启动命令用）。
func ccFindFile(a *app, name string) (ccaccounts.Account, ccaccounts.File, ccDeps, int) {
	s, d, code := ccStore(a)
	if code != ExitOK {
		return ccaccounts.Account{}, ccaccounts.File{}, d, code
	}
	f, err := s.Load()
	if err != nil {
		return ccaccounts.Account{}, f, d, ccFail(a, err)
	}
	acc, ok := f.Find(name)
	if !ok {
		fmt.Fprintf(a.stderr, "没有叫 %s 的 Claude Code 账号：用 abroad cc-account ls 看看有哪些账号\n", name)
		return acc, f, d, ExitFail
	}
	return acc, f, d, ExitOK
}

// cmdCCEnv 是 abroad cc-account env <名字>：打印一行可以 eval 的 export / unset。
func cmdCCEnv(a *app, args []string) int {
	if len(args) != 1 {
		return usageErr(a, "用法：abroad cc-account env <名字>（default 是默认账号）")
	}
	acc, _, code := ccFind(a, args[0])
	if code != ExitOK {
		return code
	}
	fmt.Fprintln(a.stdout, ccaccounts.EnvLine(acc))
	return ExitOK
}

// cmdCCRun 是 abroad cc-account run <名字> [-- <命令> [参数…]]。不带命令时执行这个账号记录的启动命令
// （ls 里“启动：”那一条；没有记录就是 claude），按空白拆成参数。
func cmdCCRun(a *app, args []string) int {
	if len(args) == 0 || len(args) == 2 || len(args) > 2 && args[1] != "--" {
		return usageErr(a, "用法：abroad cc-account run <名字> [-- <命令> [参数…]]（不带命令时用这个账号记录的启动命令；例如 abroad cc-account run caibao -- caibaoai run）")
	}
	acc, f, d, code := ccFindFile(a, args[0])
	if code != ExitOK {
		return code
	}
	argv := args[min(2, len(args)):]
	if len(argv) == 0 {
		argv = strings.Fields(f.CommandFor(acc))
	}
	if bad := ccaccounts.Blocking(d.environ); len(bad) > 0 {
		fmt.Fprintf(a.stderr, "按账号启动失败：环境里设了 %s，它会盖过各账号自己的登录，账号就分不开了。在这个终端里 unset %s（也检查 shell 配置和 settings.json 的 env）后重试。\n",
			strings.Join(bad, "、"), strings.Join(bad, " "))
		return ExitFail
	}
	rc, err := d.run(argv, ccaccounts.RunEnv(d.environ, acc))
	if err != nil {
		fmt.Fprintf(a.stderr, "按账号启动失败：执行 %s 出错（%v）。检查命令名和 PATH 后重试。\n", argv[0], err)
		return ExitFail
	}
	return rc
}

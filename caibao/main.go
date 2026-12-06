// caibao：让 Claude 经独立线路出网（本地 Agent + VPS 上的 caibao-relay），不经过本机的其他代理。
//
//	caibao init <relay:端口> <token> <证书指纹>   写入 relay 配置
//	caibao start | stop | restart               管理本地 Agent（127.0.0.1:7891）
//	caibao | caibao status | caibao test        查看状态，测出口 IP 和 Anthropic API
//	caibao run claude [参数...]                 用独立线路启动 claude
//	caibaorun [参数...]                         同上（短命令）
//	caibao run curl [参数...]                   用独立线路执行 curl，不带参数时查出口 IP
//	caibao dns [on|off]                         Claude 域名的 DNS 经 relay 解析（Windows NRPT / macOS /etc/resolver，要管理员）
//	caibao initenv [--remove]                  把代理写进 ~/.claude/settings.json（或删掉）
//	caibao service install | uninstall         登录自启的 Agent
//	caibao claude [参数...]                     旧命令别名
//
// Cursor 里把 claudeCode.claudeProcessWrapper 设为 caibaorun.exe；它按编辑器 wrapper 的约定接收 Claude.exe 和参数，
// 也兼容显式的 `caibao __vscode-wrapper <claude.exe> <参数...>` 调用。
// relay 不通就报错，不退回 Clash 或直连（出口 IP 会不一致）。
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

const (
	timezone = "Asia/Kuala_Lumpur"
	locale   = "en_MY.UTF-8"
)

var (
	dir       string
	proxyAddr = "127.0.0.1:7891" // caibao.json 的 listen 可以改
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail("找不到自身路径：%v", err)
	}
	dir = filepath.Dir(exe)
	args := os.Args[1:]
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), filepath.Ext(exe))
	shortCommand := name == "caibaorun"
	if !shortCommand && len(args) == 1 && args[0] == psProxyHookArg {
		runPSProxyHook(os.Stdin, os.Stdout) // Claude 的 PreToolUse hook，见 ps_proxy.go
		return
	}
	if !shortCommand && len(args) > 0 && args[0] == "__vscode-wrapper" {
		// Editor wrapper contract: the editor invokes
		// `caibao __vscode-wrapper <claude-exe> <args...>`.
		args = args[1:]
		if len(args) == 0 {
			fail("用法：caibao __vscode-wrapper <claude 可执行文件> [参数...]")
		}
	}

	if !shortCommand && len(args) > 0 && args[0] == "init" {
		if len(args) != 4 {
			fail("用法：caibao init <relay地址:端口> <token> <relay证书SHA-256指纹>")
		}
		if err := initConfig(args[1], args[2], strings.ToLower(args[3])); err != nil {
			fail("写配置失败：%v", err)
		}
		fmt.Println("已写入", configPath())
		return
	}
	if cfg, err = loadConfig(); err != nil {
		fail("%v", err)
	}
	if !shortCommand && len(args) > 0 && args[0] == "initenv" {
		remove := len(args) == 2 && args[1] == "--remove"
		if len(args) > 2 || (len(args) == 2 && !remove) {
			fail("用法：caibao initenv [--remove]")
		}
		p, err := initClaudeEnv(remove)
		if err != nil {
			fail("%v", err)
		}
		if remove {
			fmt.Println("已从", p, "删除代理 env 和 disableRemoteControl（原文件已备份）")
		} else {
			fmt.Println("已写入", p, "：env 代理指向本地 Agent，disableRemoteControl=true（原文件已备份）")
			fmt.Println("新开的 Claude 会话生效；已打开的会话要重开")
		}
		return
	}
	if !shortCommand && len(args) > 0 && args[0] == "service" {
		if err := serviceCommand(args[1:]); err != nil {
			fail("%v", err)
		}
		return
	}
	if !shortCommand && len(args) > 0 && args[0] == "dns" {
		if len(args) > 2 {
			fail("用法：caibao dns [on|off]")
		}
		arg := ""
		if len(args) == 2 {
			arg = args[1]
		}
		if err := dnsCommand(arg); err != nil {
			fail("%v", err)
		}
		return
	}
	if !shortCommand && len(args) == 1 {
		switch args[0] {
		case "__agent":
			os.Exit(runAgent())
		case "__service":
			os.Exit(runAgentService())
		case "stop":
			if err := stopAgent(); err != nil {
				fmt.Println("Agent 没有在运行，或停止失败：", err)
				return
			}
			fmt.Println("本地 Agent 已停止")
			return
		case "start":
			if err := ensureAgent(); err != nil {
				fail("%v", err)
			}
			status()
			return
		case "restart":
			stopAgent()
			if err := ensureAgent(); err != nil {
				fail("%v", err)
			}
			status()
			return
		case "status", "test":
			args = nil
		}
	}
	if shortCommand {
		// `caibaorun` 默认运行 PATH 中的 claude；传参数时原样透传给 claude。
		// 第一个参数是可执行文件路径时（编辑器 wrapper 调用），保留 wrapper 用法。
		if len(args) == 0 || !isExePath(args[0]) {
			if len(args) > 0 && strings.EqualFold(args[0], "claude") {
				args = args[1:]
			}
			args = append([]string{findClaude()}, args...)
		}
	} else if len(args) > 0 && strings.EqualFold(args[0], "run") {
		if len(args) < 2 || !(strings.EqualFold(args[1], "claude") || strings.EqualFold(args[1], "curl")) {
			fail("用法：caibao run claude [参数...] 或 caibao run curl [参数...]")
		}
		name := strings.ToLower(args[1])
		var program string
		if name == "claude" {
			program = findClaude()
		} else if program, err = exec.LookPath(name); err != nil {
			fail("找不到 %s，请确认已安装并已加入 PATH", name)
		}
		rest := args[2:]
		if name == "curl" && len(rest) == 0 {
			// 不带参数时查出口 IP，用来检查是否走了独立线路
			rest = []string{"-sS", "https://ipinfo.io/json"}
		}
		args = append([]string{program}, rest...)
	} else if len(args) > 0 && strings.EqualFold(args[0], "claude") {
		// 保留已有 caibao claude 用法，迁移到 run 子命令不影响旧脚本。
		args = append([]string{findClaude()}, args[1:]...)
	}
	if len(args) > 0 {
		openRunLog()
		logLine("启动 %q", args)
	}
	t0 := time.Now()
	if err := ensureAgent(); err != nil {
		logLine("Agent 检查失败（%v）：%v", time.Since(t0).Round(time.Millisecond), err)
		fail("本地 Agent 没有就绪：%v\n（不会退回 Clash 或直连，避免出口 IP 不一致）", err)
	}
	logLine("Agent 检查通过（%v）", time.Since(t0).Round(time.Millisecond))
	if len(args) == 0 {
		status()
		return
	}
	os.Exit(run(args))
}

// caibaorun.log：每次运行追加启动参数、Agent 检查、子进程退出码和子进程的完整 stderr。
// 编辑器只显示 stderr 的最后一小段，崩溃原因要看这里。没有"退出"那一行说明 caibao 是被外部结束的。
var runLog *os.File

func openRunLog() {
	p := filepath.Join(dir, "caibaorun.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 5<<20 {
		os.Rename(p, p+".old")
	}
	runLog, _ = os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func logLine(format string, a ...any) {
	if runLog == nil {
		return
	}
	prefix := fmt.Sprintf("%s [caibao %d] ", time.Now().Format("2006-01-02 15:04:05.000"), os.Getpid())
	logMu.Lock()
	fmt.Fprintf(runLog, prefix+format+"\n", a...)
	logMu.Unlock()
}

// 优先用原生安装的 claude（~/.local/bin/claude[.exe]）；Windows 上 npm 版的 claude.cmd 会多套一层 cmd.exe
func findClaude() string {
	program, err := findClaudeOptional()
	if err != nil {
		fail("找不到 claude，请确认已安装并已加入 PATH")
	}
	return program
}
func findClaudeOptional() (string, error) {
	if home, err := os.UserHomeDir(); err == nil {
		native := filepath.Join(home, ".local", "bin", "claude"+exeSuffix)
		if _, err := os.Stat(native); err == nil {
			return native, nil
		}
	}
	return exec.LookPath("claude")
}

// newClaudeCommand handles the Windows npm shim. Running a
// .cmd directly via CreateProcess is unreliable; npm ships a sibling claude.ps1.
func newClaudeCommand(program string, args ...string) *exec.Cmd {
	if strings.EqualFold(filepath.Ext(program), ".cmd") {
		ps1 := strings.TrimSuffix(program, filepath.Ext(program)) + ".ps1"
		if _, err := os.Stat(ps1); err == nil {
			argv := []string{"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", ps1}
			argv = append(argv, args...)
			return exec.Command("powershell.exe", argv...)
		}
		return exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", ps1)
	}
	return exec.Command(program, args...)
}

func claudeProxyEnvironment(env []string) []string {
	proxy := localProxyURL()
	env = unsetEnv(env, "ALL_PROXY", "all_proxy")
	for k, v := range map[string]string{
		"HTTP_PROXY": proxy, "http_proxy": proxy,
		"HTTPS_PROXY": proxy, "https_proxy": proxy,
		"NO_PROXY": "localhost,127.0.0.1,::1", "no_proxy": "localhost,127.0.0.1,::1",
		"npm_config_proxy": proxy, "npm_config_https_proxy": proxy,
	} {
		env = setEnv(env, k, v)
	}
	return env
}

func isExePath(s string) bool {
	return strings.ContainsAny(s, `/\`) || strings.EqualFold(filepath.Ext(s), ".exe")
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "caibao: "+format+"\n", a...)
	os.Exit(1)
}

// 经本地 Agent 和 relay CONNECT 一下 api.anthropic.com:443，能拿到 200 就算整条线路通
func proxyOK() bool {
	c, err := net.DialTimeout("tcp", proxyAddr, time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(15 * time.Second))
	auth := base64.StdEncoding.EncodeToString([]byte("caibao:" + cfg.LocalPass))
	fmt.Fprintf(c, "CONNECT api.anthropic.com:443 HTTP/1.1\r\nHost: api.anthropic.com:443\r\nProxy-Authorization: Basic %s\r\n\r\n", auth)
	line, err := bufio.NewReader(c).ReadString('\n')
	return err == nil && strings.Contains(line, " 200")
}

func status() {
	fmt.Printf("本地 Agent：http://%s（relay：%s）\n", proxyAddr, cfg.Relay)
	if h, err := healthCheck(); err != nil {
		fmt.Println("Agent 状态：没有运行", err)
	} else {
		fmt.Printf("Agent 状态：pid %d，启动于 %s，活动连接 %d，累计 %d，失败 %d\n", h.PID, h.Started, h.Active, h.Total, h.Failed)
	}
	pu, _ := url.Parse(localProxyURL())
	hc := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	if resp, err := hc.Get("https://ipinfo.io/json"); err != nil {
		fmt.Println("出口 IP：查询失败", err)
	} else {
		var v struct{ IP, Country, City, Timezone, Org string }
		json.NewDecoder(resp.Body).Decode(&v)
		resp.Body.Close()
		fmt.Printf("出口 IP：%s  %s/%s  %s  %s\n", v.IP, v.Country, v.City, v.Timezone, v.Org)
	}
	if resp, err := hc.Get("https://api.anthropic.com/"); err != nil {
		fmt.Println("Anthropic API：失败", err)
	} else {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		fmt.Printf("Anthropic API：HTTP %d（通）\n", resp.StatusCode)
	}
	// 线路测试：Cloudflare 看到的出口 IP、机房、延迟
	t0 := time.Now()
	if resp, err := hc.Get("https://claude.com/cdn-cgi/trace"); err != nil {
		fmt.Println("claude.com 线路：失败", err)
	} else {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		kv := map[string]string{}
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				kv[k] = v
			}
		}
		fmt.Printf("claude.com 线路：ip=%s 地区=%s 机房=%s 用时 %dms\n", kv["ip"], kv["loc"], kv["colo"], time.Since(t0).Milliseconds())
	}
	dnsStatus()
	claudeSetupStatus()
	if flagFile("notz") {
		fmt.Println("给子进程的设置：不设 TZ/LANG（notz）")
	} else {
		fmt.Printf("给子进程的设置：TZ=%s  LANG=%s\n", timezone, locale)
	}
}

func run(args []string) int {
	env := os.Environ()
	// 开关文件放在 caibao.exe 同目录，存在即生效，不用重新编译：
	// notz  不设 TZ/LANG（用系统时区）；nojob 不用 Job Object
	noTZ, noJob := flagFile("notz"), flagFile("nojob")
	logLine("开关：notz=%v nojob=%v", noTZ, noJob)
	vars := map[string]string{
		"HTTPS_PROXY": localProxyURL(), "https_proxy": localProxyURL(),
		"HTTP_PROXY": localProxyURL(), "http_proxy": localProxyURL(),
		"NO_PROXY": "localhost,127.0.0.1,::1", "no_proxy": "localhost,127.0.0.1,::1",
		"npm_config_proxy": localProxyURL(), "npm_config_https_proxy": localProxyURL(),
	}
	if !noTZ {
		vars["TZ"], vars["LANG"] = timezone, locale
	}
	for k, v := range vars {
		env = setEnv(env, k, v)
	}
	env = unsetEnv(env, "ALL_PROXY", "all_proxy")
	// 终端里交互运行 claude 时，claude 的报错不经过 caibao，让它自己把调试日志写到 claude-debug.log。
	// 只在没有子命令（不带参数或第一个参数是选项）且没指定 debug 时加，避免影响 `claude mcp ...` 这类子命令
	if isConsole(os.Stdout) && strings.HasPrefix(strings.ToLower(filepath.Base(args[0])), "claude") &&
		(len(args) == 1 || strings.HasPrefix(args[1], "-")) && !hasDebugFlag(args[1:]) {
		p := filepath.Join(dir, "claude-debug.log")
		if fi, err := os.Stat(p); err == nil && fi.Size() > 20<<20 {
			os.Rename(p, p+".old")
		}
		args = append([]string{args[0], "--debug-file", p}, args[1:]...)
		logLine("claude 调试日志：%s", p)
	}
	var cmd *exec.Cmd
	if strings.HasPrefix(strings.ToLower(filepath.Base(args[0])), "claude") {
		cmd = newClaudeCommand(args[0], args[1:]...)
	} else {
		cmd = exec.Command(args[0], args[1:]...)
	}
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	// 诊断（见 diag.go）。stdio 是控制台时（终端交互）不接管，只做进程/网卡/父进程监视
	var stdinTail, stdoutTail *tailBuf
	var stdinW io.WriteCloser
	if runLog != nil {
		logLine("stdio 是控制台：stdin=%v stdout=%v stderr=%v，父进程 pid=%d",
			isConsole(os.Stdin), isConsole(os.Stdout), isConsole(os.Stderr), os.Getppid())
		if !isConsole(os.Stderr) {
			cmd.Stderr = stderrTee{}
		}
		if !isConsole(os.Stdout) {
			stdoutTail = &tailBuf{max: tailSize}
			cmd.Stdout = &stdoutTee{tail: stdoutTail}
		}
		if !isConsole(os.Stdin) {
			stdinTail = &tailBuf{max: tailSize}
			cmd.Stdin = nil
			var err error
			if stdinW, err = cmd.StdinPipe(); err != nil {
				logLine("创建 stdin 管道失败：%v", err)
				cmd.Stdin, stdinTail, stdinW = os.Stdin, nil, nil
			}
		}
		// 子进程退出后最多再等 3 秒把 stdout/stderr 收完，防止孙进程占着管道导致一直不返回
		cmd.WaitDelay = 3 * time.Second
	}

	// Ctrl+C 交给子进程自己处理（同一进程组/控制台会收到），这里等它退出（收到时记一行）；
	// macOS 上 SIGTERM/SIGHUP 不会自动到子进程，转发过去，让 claude 跟着退出
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, append([]os.Signal{os.Interrupt}, childForwardSignals...)...)
	go func() {
		for s := range sigs {
			logLine("收到信号：%v", s)
			if s != os.Interrupt && cmd.Process != nil {
				cmd.Process.Signal(s)
			}
		}
	}()

	// Windows：Job Object 让 claude 跟着 caibao 一起结束（见 platform_windows.go）
	guard := newChildGuard(!noJob)
	t0 := time.Now()
	if err := cmd.Start(); err != nil {
		logLine("启动 %s 失败：%v", args[0], err)
		fmt.Fprintf(os.Stderr, "caibao: 启动 %s 失败：%v\n", args[0], err)
		return 1
	}
	logLine("子进程 pid=%d", cmd.Process.Pid)
	guard.attach(cmd.Process.Pid)
	stop := make(chan struct{})
	ring := &eventRing{}
	if runLog != nil {
		if stdinW != nil {
			go pumpStdin(stdinW, stdinTail)
		}
		watchParent(stop)
		watchProcesses(stop, ring)
		watchNetwork(stop, ring)
	}
	err := cmd.Wait()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		code = 1
	}
	logLine("子进程退出 code=%d (%#x)，运行 %v，err=%v", code, uint32(code), time.Since(t0).Round(time.Millisecond), err)
	if code != 0 && runLog != nil {
		// 进程结束事件要下一轮快照才进环，监视再跑一会儿
		time.Sleep(3 * procInterval)
		close(stop)
		dumpDiag(ring, stdinTail, stdoutTail)
	} else {
		close(stop)
	}
	return code
}

func hasDebugFlag(args []string) bool {
	for _, a := range args {
		if a == "-d" || strings.HasPrefix(a, "--debug") {
			return true
		}
	}
	return false
}

func flagFile(name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

// 先删掉同名的再加（Windows 不区分大小写，连 https_proxy 这类变体一起删）
func setEnv(env []string, k, v string) []string {
	out := env[:0]
	for _, e := range env {
		if i := strings.Index(e, "="); i > 0 && envKeyEqual(e[:i], k) {
			continue
		}
		out = append(out, e)
	}
	return append(out, k+"="+v)
}

func unsetEnv(env []string, keys ...string) []string {
	out := env[:0]
	for _, e := range env {
		i := strings.IndexByte(e, '=')
		if i <= 0 {
			out = append(out, e)
			continue
		}
		remove := false
		for _, key := range keys {
			if envKeyEqual(e[:i], key) {
				remove = true
				break
			}
		}
		if !remove {
			out = append(out, e)
		}
	}
	return out
}

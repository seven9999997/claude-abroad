// macOS：Agent 作为 launchd LaunchAgent 运行，登录后自动启动，异常退出后由 launchd 重新拉起。
//
//   - caibao service install    写入 ~/Library/LaunchAgents/com.caibao.agent.plist 并加载（不要用 sudo）
//   - caibao service uninstall  卸载并删除 plist
//   - caibao service            查看状态
//
// KeepAlive 只在非正常退出时重启：caibao stop（控制接口）和 SIGTERM 都是正常退出（码 0），不会被拉起。
package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const launchdLabel = "com.caibao.agent"

func launchdPlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
}

func launchdDomain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }
func launchdTarget() string { return launchdDomain() + "/" + launchdLabel }

func launchctl(args ...string) (string, error) {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// macOS 没有 __service 模式，launchd 直接运行 __agent；保留入口让两个平台的 main 一致
func runAgentService() int { return runAgent() }

func serviceInstalled() bool {
	_, err := os.Stat(launchdPlistPath())
	return err == nil
}

func startService() error {
	// 已加载就 kickstart（在运行则什么也不做）；没加载就 bootstrap，RunAtLoad 会启动它
	if _, err := launchctl("kickstart", launchdTarget()); err == nil {
		return nil
	}
	if out, err := launchctl("bootstrap", launchdDomain(), launchdPlistPath()); err != nil {
		return fmt.Errorf("launchctl bootstrap 失败：%v %s", err, out)
	}
	return nil
}

// 通过控制接口让 Agent 正常退出；launchd 不会重新拉起
func stopService() error {
	if _, err := healthCheck(); err != nil {
		return nil
	}
	return stopAgentProcess()
}

func serviceCommand(args []string) error {
	if len(args) == 0 {
		return printServiceStatus()
	}
	switch args[0] {
	case "install":
		return installService()
	case "uninstall":
		return uninstallService()
	}
	return errors.New("用法：caibao service [install|uninstall]")
}

func installService() error {
	if os.Geteuid() == 0 {
		return errors.New("不要用 sudo 运行：LaunchAgent 装在当前用户下，直接 caibao service install")
	}
	if _, err := healthCheck(); err == nil {
		if err := stopAgentProcess(); err != nil {
			return fmt.Errorf("停止正在运行的 Agent 失败：%v", err)
		}
	}
	launchctl("bootout", launchdTarget()) // 卸掉旧的定义；没加载过会报错，忽略
	exe := copyAgentExe()

	p := launchdPlistPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p, launchdPlist(exe), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%v", p, err)
	}
	if out, err := launchctl("bootstrap", launchdDomain(), p); err != nil {
		return fmt.Errorf("launchctl bootstrap 失败：%v %s", err, out)
	}
	if err := waitAgentHealthy(); err != nil {
		return err
	}
	fmt.Println("已安装 LaunchAgent", launchdLabel, "：登录后自动启动，异常退出后自动拉起")
	return nil
}

func launchdPlist(exe string) []byte {
	esc := func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	logPath := filepath.Join(dir, "agent.stdout.log")
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + esc(exe) + `</string>
		<string>__agent</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>5</integer>
	<key>StandardOutPath</key>
	<string>` + esc(logPath) + `</string>
	<key>StandardErrorPath</key>
	<string>` + esc(logPath) + `</string>
</dict>
</plist>
`)
}

func uninstallService() error {
	if os.Geteuid() == 0 {
		return errors.New("不要用 sudo 运行，直接 caibao service uninstall")
	}
	if !serviceInstalled() {
		fmt.Println("LaunchAgent", launchdLabel, "没有安装")
		return nil
	}
	launchctl("bootout", launchdTarget()) // 会给 Agent 发 SIGTERM
	if err := os.Remove(launchdPlistPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := healthCheck(); err == nil {
		stopAgentProcess()
	}
	fmt.Println("已删除 LaunchAgent", launchdLabel, "（之后运行 caibao 命令时，Agent 会按需在后台启动）")
	return nil
}

func printServiceStatus() error {
	if !serviceInstalled() {
		fmt.Println("服务：未安装（安装：caibao service install）")
		return nil
	}
	out, err := launchctl("print", launchdTarget())
	if err != nil {
		fmt.Printf("服务：%s 已安装但没有加载（caibao start 会加载并启动）\n", launchdLabel)
		return nil
	}
	state, pid := "?", "-"
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "state = "); ok && state == "?" {
			state = v
		}
		if v, ok := strings.CutPrefix(l, "pid = "); ok && pid == "-" {
			pid = v
		}
	}
	fmt.Printf("服务：%s  %s  登录自动启动  PID %s\n  %s\n", launchdLabel, state, pid, launchdPlistPath())
	return nil
}

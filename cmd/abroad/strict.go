package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"claude-abroad/internal/daemon"
)

// ---- v0.76：严格管控（默认关）----
//
// strict show 只读；on、off 要 sudo（敏感级别，本地先检查）。打开要确认两次：先打印后果（daemon.StrictControlConsequences，
// 和后台同一份文字）输入 yes，再原样输入 StrictControlPhrase；任何一次没对上都不发请求。--yes 两次都跳过（给应用经系统
// 密码框执行用：应用里自己做了两次确认）。

// StrictControlPhrase 是第二次确认要原样输入的一句话。
const StrictControlPhrase = "我知道会断开 Claude"

func strictText(v daemon.StrictControlView) []string {
	if !v.Available {
		return []string{"严格管控：" + daemon.LaunchControlOffNote}
	}
	var lines []string
	switch {
	case !v.On:
		lines = append(lines, "严格管控："+daemon.StrictControlOffNote+"。打开：sudo abroad strict on")
	case v.Done:
		lines = append(lines, "严格管控：已打开（不在“已启用”时结束 Claude、锁 Claude 域名、回国后拦 Anthropic 地址段）。关闭：sudo abroad strict off")
	default:
		lines = append(lines, "严格管控：已打开，但首次准备没有完成（看下面的说明）。关闭：sudo abroad strict off")
	}
	return append(lines, v.Notes...)
}

func cmdStrictShow(a *app, args []string) int {
	if len(args) != 0 {
		return usageErr(a, "strict show 不带参数")
	}
	resp, code := a.call("GET", "/v1/settings/strict-control", nil)
	if code != ExitOK {
		return code
	}
	return a.out(resp, func() {
		var v daemon.StrictControlView
		_ = json.Unmarshal(resp.Body, &v)
		for _, l := range strictText(v) {
			fmt.Fprintln(a.stdout, l)
		}
	})
}

func cmdStrictSet(on bool) func(a *app, args []string) int {
	return func(a *app, args []string) int {
		if len(args) != 0 {
			return usageErr(a, "strict on|off 不带参数")
		}
		if on && !a.confirmStrictOn() {
			return ExitConfirm
		}
		resp, code := a.call("PUT", "/v1/settings/strict-control", map[string]bool{"enabled": on})
		if code != ExitOK {
			return code
		}
		return a.out(resp, func() {
			var v daemon.StrictControlView
			_ = json.Unmarshal(resp.Body, &v)
			for _, l := range strictText(v) {
				fmt.Fprintln(a.stdout, l)
			}
		})
	}
}

// confirmStrictOn 是两次确认；返回假时什么请求都不发。
func (a *app) confirmStrictOn() bool {
	pw := a.stdout
	if a.json {
		pw = a.stderr
	}
	fmt.Fprintln(pw, "打开严格管控的后果：")
	for _, l := range daemon.StrictControlConsequences {
		fmt.Fprintln(pw, "  · "+l)
	}
	if a.yes {
		return true
	}
	if !a.isTerminal() {
		fmt.Fprintln(a.stderr, "需要确认两次：请在终端里运行并确认，或加 --yes；什么都没有改动")
		return false
	}
	fmt.Fprint(pw, "第一次确认：输入 yes 继续：")
	s := strings.ToLower(strings.TrimSpace(a.readLine()))
	if s != "yes" && s != "y" && s != "是" {
		fmt.Fprintln(a.stderr, "没有确认，什么都没有改动")
		return false
	}
	fmt.Fprintf(pw, "第二次确认：原样输入“%s”：", StrictControlPhrase)
	if strings.TrimSpace(a.readLine()) != StrictControlPhrase {
		fmt.Fprintln(a.stderr, "第二次确认没有对上，什么都没有改动")
		return false
	}
	return true
}

// PowerShell 5.1 兼容：Claude 的 PowerShell 工具用 -NoProfile 启动，而 Invoke-RestMethod / Invoke-WebRequest
// 不读 HTTPS_PROXY，只认系统代理，所以会绕过 Agent 直连。
//
// caibao initenv 在 ~/.claude/settings.json 注册一个 PreToolUse hook（matcher=PowerShell），
// Claude 每次执行 PowerShell 命令前调用 `caibao __ps-proxy-hook`，在命令前插一段前导：
// 从 HTTPS_PROXY（含 Basic 口令）设置 [System.Net.WebRequest]::DefaultWebProxy。
// 没有 HTTPS_PROXY、或是 PowerShell 7（本身就读环境变量）时前导什么都不做。
package main

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

const psProxyMarker = "# caibao-ps-proxy"

// 内网/本机地址不走代理（relay 会拒绝这些目标），和 claudeNoProxy 对应
const psProxyPrelude = psProxyMarker + "\n" +
	`if ($env:HTTPS_PROXY -and $PSVersionTable.PSVersion.Major -lt 6) { try { ` +
	`$__cbU = [Uri]$env:HTTPS_PROXY; ` +
	`$__cbP = New-Object System.Net.WebProxy(('{0}://{1}:{2}' -f $__cbU.Scheme, $__cbU.Host, $__cbU.Port), $true, ` +
	`@('://127\.', '://10\.', '://192\.168\.', '://172\.(1[6-9]|2\d|3[01])\.', '://0\.0\.0\.0', '://\[::1\]', '://localhost', '\.local(:\d+)?$')); ` +
	`if ($__cbU.UserInfo) { $__cbC = $__cbU.UserInfo.Split(':', 2); ` +
	`$__cbP.Credentials = New-Object System.Net.NetworkCredential([Uri]::UnescapeDataString($__cbC[0]), [Uri]::UnescapeDataString($__cbC[-1])) }; ` +
	`[System.Net.WebRequest]::DefaultWebProxy = $__cbP } catch {} }` + "\n"

// runPSProxyHook 读 PreToolUse 的 stdin JSON，输出带 updatedInput 的 JSON。
// 任何意外都不输出（hook 不改写，命令照常执行），绝不阻断 Claude。
func runPSProxyHook(in io.Reader, out io.Writer) {
	var ev struct {
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if err := json.NewDecoder(io.LimitReader(in, 16<<20)).Decode(&ev); err != nil || ev.ToolName != "PowerShell" {
		return
	}
	cmd, ok := ev.ToolInput["command"].(string)
	if !ok || strings.HasPrefix(cmd, psProxyMarker) {
		return
	}
	ev.ToolInput["command"] = psProxyPrelude + cmd
	json.NewEncoder(out).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName": "PreToolUse",
			"updatedInput":  ev.ToolInput,
		},
	})
}

const psProxyHookArg = "__ps-proxy-hook"

func isPSProxyHook(h any) bool {
	m, _ := h.(map[string]any)
	args, _ := m["args"].([]any)
	for _, a := range args {
		if a == psProxyHookArg {
			return true
		}
	}
	return false
}

// setPSProxyHook 在 settings 里增删 caibao 的 PowerShell hook，别的 hook 原样保留；重复运行不会重复添加。
func setPSProxyHook(settings map[string]any, remove bool) {
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	groups, _ := hooks["PreToolUse"].([]any)
	var kept []any
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		inner, _ := gm["hooks"].([]any)
		var rest []any
		for _, h := range inner {
			if !isPSProxyHook(h) {
				rest = append(rest, h)
			}
		}
		if gm == nil || len(rest) > 0 {
			if gm != nil {
				gm["hooks"] = rest
			}
			kept = append(kept, g)
		}
	}
	if !remove {
		kept = append(kept, map[string]any{
			"matcher": "PowerShell",
			"hooks": []any{map[string]any{
				"type":    "command",
				"command": filepath.Join(dir, "caibao"+exeSuffix),
				"args":    []any{psProxyHookArg},
				"timeout": 10,
			}},
		})
	}
	if len(kept) == 0 {
		delete(hooks, "PreToolUse")
	} else {
		hooks["PreToolUse"] = kept
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	} else {
		settings["hooks"] = hooks
	}
}

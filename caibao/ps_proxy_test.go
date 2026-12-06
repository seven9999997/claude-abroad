package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPSProxyHookRewritesPowerShell(t *testing.T) {
	in := `{"tool_name":"PowerShell","tool_input":{"command":"irm https://ipinfo.io/ip","description":"x","timeout":5000}}`
	var out bytes.Buffer
	runPSProxyHook(strings.NewReader(in), &out)
	var res struct {
		HookSpecificOutput struct {
			HookEventName string         `json:"hookEventName"`
			UpdatedInput  map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("bad output %q: %v", out.String(), err)
	}
	h := res.HookSpecificOutput
	if h.HookEventName != "PreToolUse" {
		t.Fatalf("event = %q", h.HookEventName)
	}
	cmd := h.UpdatedInput["command"].(string)
	if !strings.HasPrefix(cmd, psProxyMarker) || !strings.HasSuffix(cmd, "\nirm https://ipinfo.io/ip") {
		t.Fatalf("command not prefixed: %q", cmd)
	}
	if h.UpdatedInput["description"] != "x" || h.UpdatedInput["timeout"] != float64(5000) {
		t.Fatalf("other fields lost: %v", h.UpdatedInput)
	}

	// 已经带前导的命令、其他工具、坏输入：都不输出
	for _, s := range []string{
		`{"tool_name":"PowerShell","tool_input":{"command":` + mustJSON(cmd) + `}}`,
		`{"tool_name":"Bash","tool_input":{"command":"ls"}}`,
		`not json`,
	} {
		out.Reset()
		runPSProxyHook(strings.NewReader(s), &out)
		if out.Len() != 0 {
			t.Fatalf("expected no output for %q, got %q", s, out.String())
		}
	}
}

func TestSetPSProxyHookIdempotentAndKeepsOthers(t *testing.T) {
	other := map[string]any{"matcher": "Bash", "hooks": []any{map[string]any{"type": "command", "command": "log"}}}
	s := map[string]any{"hooks": map[string]any{"PreToolUse": []any{other}, "Stop": []any{"keep"}}}
	setPSProxyHook(s, false)
	setPSProxyHook(s, false)
	pre := s["hooks"].(map[string]any)["PreToolUse"].([]any)
	if len(pre) != 2 {
		t.Fatalf("want other + one caibao hook, got %d: %v", len(pre), pre)
	}
	setPSProxyHook(s, true)
	hooks := s["hooks"].(map[string]any)
	pre = hooks["PreToolUse"].([]any)
	if len(pre) != 1 || pre[0].(map[string]any)["matcher"] != "Bash" || hooks["Stop"] == nil {
		t.Fatalf("remove touched other hooks: %v", hooks)
	}

	empty := map[string]any{}
	setPSProxyHook(empty, false)
	setPSProxyHook(empty, true)
	if _, ok := empty["hooks"]; ok {
		t.Fatalf("hooks key should be gone: %v", empty)
	}
}

func mustJSON(s string) string { b, _ := json.Marshal(s); return string(b) }

// caibao.json：relay 地址、token、relay 证书指纹，以及本地代理口令和控制 token。
// 放在 caibao.exe 同目录，只有当前用户能读；status、日志里都不打印这些值。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type config struct {
	Relay        string `json:"relay"`             // VPS 上 caibao-relay 的 host:port
	Token        string `json:"token"`             // relay token（VPS 只存它的 SHA-256）
	RelayCertSHA string `json:"relay_cert_sha256"` // relay 自签证书的 SHA-256 指纹
	LocalPass    string `json:"local_password"`    // 本地代理 Basic 认证口令，只用于 127.0.0.1
	ControlToken string `json:"control_token"`     // 本地 Agent 控制接口 token，和口令分开
	Listen       string `json:"listen,omitempty"`  // 本地代理地址，默认 127.0.0.1:7891，只能是 127.0.0.1
	// 本地 DNS（见 dns.go）：监听地址（默认 127.0.0.1:53）、经 relay 的上游（默认 1.1.1.1:53）、NRPT 接管的域名
	DNSListen   string   `json:"dns_listen,omitempty"`
	DNSUpstream string   `json:"dns_upstream,omitempty"`
	DNSDomains  []string `json:"dns_domains,omitempty"`
}

var cfg *config

func configPath() string { return filepath.Join(dir, "caibao.json") }

func loadConfig() (*config, error) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("还没有配置，先运行：caibao init <relay地址:端口> <token> <证书指纹>")
		}
		return nil, err
	}
	var c config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s 格式不对：%v", configPath(), err)
	}
	if c.Relay == "" || c.Token == "" || c.RelayCertSHA == "" || c.LocalPass == "" || c.ControlToken == "" {
		return nil, fmt.Errorf("%s 缺少字段，重新运行 caibao init", configPath())
	}
	if c.Listen != "" {
		if h, _, err := net.SplitHostPort(c.Listen); err != nil || h != "127.0.0.1" {
			return nil, fmt.Errorf("listen 只能是 127.0.0.1:<端口>")
		}
		proxyAddr = c.Listen
	}
	if c.DNSListen != "" {
		if h, _, err := net.SplitHostPort(c.DNSListen); err != nil || h != "127.0.0.1" {
			return nil, fmt.Errorf("dns_listen 只能是 127.0.0.1:<端口>")
		}
	}
	return &c, nil
}

// caibao init：写入 relay 信息；本地口令、控制 token 和可选设置已有就保留，口令和 token 没有就生成
func initConfig(relay, token, fp string) error {
	c := &config{Relay: relay, Token: token, RelayCertSHA: fp}
	if old, err := loadConfig(); err == nil {
		c.LocalPass, c.ControlToken = old.LocalPass, old.ControlToken
		c.Listen, c.DNSListen, c.DNSUpstream, c.DNSDomains = old.Listen, old.DNSListen, old.DNSUpstream, old.DNSDomains
	}
	if c.LocalPass == "" {
		c.LocalPass = randHex(32)
	}
	if c.ControlToken == "" {
		c.ControlToken = randHex(32)
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

// 写进 ~/.claude/settings.json：
//   - env 里放代理（大小写各一份）和 NO_PROXY，任何方式启动的 claude 及其子进程都走 Agent
//   - disableRemoteControl=true，关掉 Remote Control（和 claude.ai 的长连接）
//   - PreToolUse hook 让 PowerShell 5.1 的 Invoke-RestMethod/WebRequest 也走代理（见 ps_proxy.go）
//
// 其他配置原样保留；改之前备份成 settings.json.bak-caibao-<时间>。remove=true 时只删掉这几项。
var claudeProxyEnvKeys = []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy", "NO_PROXY"}

const claudeNoProxy = "localhost,127.0.0.1,::1,0.0.0.0,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,.local"

func initClaudeEnv(remove bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(home, ".claude", "settings.json")
	settings := map[string]any{}
	b, err := os.ReadFile(p)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &settings); err != nil {
			return "", fmt.Errorf("%s 不是合法 JSON，没有改动：%v", p, err)
		}
		if err := os.WriteFile(p+".bak-caibao-"+time.Now().Format("20060102-150405"), b, 0o600); err != nil {
			return "", fmt.Errorf("备份失败，没有改动：%v", err)
		}
	case errors.Is(err, os.ErrNotExist):
		os.MkdirAll(filepath.Dir(p), 0o700)
	default:
		return "", err
	}

	env, _ := settings["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	if remove {
		for _, k := range claudeProxyEnvKeys {
			delete(env, k)
		}
		delete(settings, "disableRemoteControl")
	} else {
		for _, k := range claudeProxyEnvKeys[:4] {
			env[k] = localProxyURL()
		}
		env["NO_PROXY"] = claudeNoProxy
		settings["disableRemoteControl"] = true
	}
	setPSProxyHook(settings, remove || !psProxyHookSupported) // macOS 没有 PowerShell 5.1，不需要这个 hook
	if len(env) == 0 {
		delete(settings, "env")
	} else {
		settings["env"] = env
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o600); err != nil {
		return "", err
	}
	return p, os.Rename(tmp, p)
}

// status 里检查：settings.json 是否已 initenv 且口令和当前一致、claude 用的是不是原生版、用户环境变量里有没有遗留代理
func claudeSetupStatus() {
	home, _ := os.UserHomeDir()
	var s struct {
		Env                  map[string]any `json:"env"`
		DisableRemoteControl bool           `json:"disableRemoteControl"`
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	switch {
	case err != nil || json.Unmarshal(b, &s) != nil:
		fmt.Println("Claude 配置：读不到 ~/.claude/settings.json，运行 caibao initenv")
	case s.Env["HTTPS_PROXY"] == nil:
		fmt.Println("Claude 配置：没有代理 env，运行 caibao initenv")
	case s.Env["HTTPS_PROXY"] != localProxyURL():
		fmt.Println("Claude 配置：代理 env 和当前本地口令不一致，重新运行 caibao initenv")
	case !s.DisableRemoteControl:
		fmt.Println("Claude 配置：Remote Control 没关，运行 caibao initenv")
	default:
		fmt.Println("Claude 配置：代理 env 已就绪，Remote Control 已关闭")
	}
	fmt.Println("Claude 程序：", findClaude())
	// Windows 用户环境变量里遗留的代理只提示，不改
	for _, n := range []string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY", "NO_PROXY"} {
		if v := userEnv(n); v != "" {
			fmt.Printf("提示：Windows 用户环境变量里有 %s=%s，Claude 里会被 settings.json 覆盖，其他程序仍会用它\n", n, redactURL(v))
		}
	}
}

func redactURL(v string) string {
	if i, j := strings.Index(v, "://"), strings.LastIndex(v, "@"); i >= 0 && j > i {
		return v[:i+3] + "***" + v[j:]
	}
	return v
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

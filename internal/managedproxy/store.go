// Package managedproxy owns Cage's private proxy sources and generated core configuration.
package managedproxy

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const Group = "CAGE"
const MaxImport = 8 << 20
const maxStoreSize = 32 << 20

type Node struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
	// UDP 是来源里声明的 udp: true（Config["udp"] 导入时一律改成 false，Cage 的 Runtime 不变）。
	// 只给虚拟机主代理判断路线能否转 UDP 用（VMRuntimeConfig）；旧存储没有这个字段，按 false。
	UDP bool `json:"udp,omitempty"`
}

// CarriesUDP 报告这个节点在 mihomo（guest/manifest.json 里的版本，v1.19.34）里转不转 UDP：hysteria、hysteria2、tuic
// 写死转（不看 udp 选项，订阅里常常不写 udp）；http、ssh 写死不转；其余按来源声明的 udp。下发时判断路线能否转 UDP、
// 节点列表里的“UDP 会被拦截”都用它（v0.79a）。
func (n Node) CarriesUDP() bool {
	switch n.Type {
	case "hysteria", "hysteria2", "tuic":
		return true
	case "http", "ssh":
		return false
	}
	return n.UDP
}

type Source struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	URL       string      `json:"url,omitempty"`
	Interval  int         `json:"interval_hours"`
	Updated   time.Time   `json:"updated_at"`
	Attempted time.Time   `json:"attempted_at"`
	Error     string      `json:"error,omitempty"`
	Usage     string      `json:"usage,omitempty"`
	Nodes     []Node      `json:"nodes"`
	Skipped   []NodeIssue `json:"skipped,omitempty"`
}
type Store struct {
	Version  int      `json:"version"`
	Port     int      `json:"port"`
	Auth     string   `json:"auth"`
	Revision string   `json:"revision"`
	Selected string   `json:"selected"`
	Chain    []string `json:"chain,omitempty"`
	Sources  []Source `json:"sources"`
}

func Token() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Dir(profile string) string { return filepath.Join(profile, "proxy") }
func Socket(profile string) string {
	h := sha256.Sum256([]byte(filepath.Clean(profile)))
	if runtime.GOOS == "windows" {
		return filepath.Join(os.TempDir(), fmt.Sprintf("cage-proxy-%x", h[:8]), "control.sock")
	}
	return filepath.Join("/tmp", fmt.Sprintf("cage-proxy-%d-%x", os.Getuid(), h[:8]), "control.sock")
}
func Load(profile string) (Store, error) {
	var s Store
	f, err := os.Open(filepath.Join(Dir(profile), "sources.json"))
	if os.IsNotExist(err) {
		return Store{Version: 1, Port: 17896, Auth: Token(), Sources: []Source{}}, nil
	}
	if err != nil {
		return s, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxStoreSize+1))
	if err != nil {
		return s, err
	}
	if len(b) > maxStoreSize || json.Unmarshal(b, &s) != nil || s.Version != 1 || s.Port < 1024 || s.Port > 65535 || len(s.Auth) != 48 {
		return s, errors.New("Cage 代理配置无效，请恢复私有配置备份")
	}
	return s, nil
}

// Write 原子地写私有文件：目录 0700（必须是真目录），临时文件 0600 → fsync → rename。
// （M4-8 起不再依赖 Cage 遗留的 internal/host。）
func Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return errors.New("私有目录必须是真目录")
	}
	if fi.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, ".proxy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0o600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (s Store) Save(profile string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > maxStoreSize {
		return errors.New("代理来源配置总大小超过 32 MiB，请减少来源或节点；原配置已保留")
	}
	return Write(filepath.Join(Dir(profile), "sources.json"), b)
}
func (s Store) Endpoint() string { return fmt.Sprintf("socks5://cage:%s@127.0.0.1:%d", s.Auth, s.Port) }
func (s Store) Find(id string) (Node, bool) {
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if n.ID == id {
				return n, true
			}
		}
	}
	return Node{}, false
}
func (s Store) Count() int {
	n := 0
	for _, src := range s.Sources {
		n += len(src.Nodes)
	}
	return n
}
func (s *Store) Import(name, rawURL string, data []byte, id string, interval int, usage string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return errors.New("请填写 1–100 字节的来源名称")
	}
	if interval < 0 || interval > 168 {
		return errors.New("更新间隔应为 0–168 小时，0 表示手动更新")
	}
	if id == "" {
		id = Token()[:16]
	}
	nodes, skipped, err := parseNodes(data, id)
	if err != nil {
		return err
	}
	src := Source{ID: id, Name: name, URL: rawURL, Interval: interval, Updated: time.Now(), Attempted: time.Now(), Nodes: nodes, Usage: usage, Skipped: skipped}
	for i := range s.Sources {
		if s.Sources[i].ID == id {
			// Refresh must retain every hop of the saved route, including legacy
			// node-level dialers. A partial import cannot shorten a working chain.
			route, routeErr := s.Route()
			if s.Selected != "" && routeErr != nil {
				return routeErr
			}
			available := make(map[string]bool, len(nodes))
			for _, n := range nodes {
				available[n.ID] = true
			}
			required := make(map[string]bool, len(route))
			for _, hop := range route {
				required[hop] = true
			}
			for _, old := range s.Sources[i].Nodes {
				if required[old.ID] && !available[old.ID] {
					reason := "节点未包含在更新中"
					for _, issue := range skipped {
						if issue.Name == old.Name {
							reason = issue.Reason
							break
						}
					}
					return fmt.Errorf("订阅更新移除或跳过了当前出口或中转节点 %q：%s；原配置已保留，请先应用其他节点再更新", old.Name, reason)
				}
			}
			s.Sources[i] = src
			return nil
		}
	}
	s.Sources = append(s.Sources, src)
	return nil
}

func unsafeOption(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, v := range x {
			if unsafeField(k, v) {
				return true
			}
		}
	case map[any]any:
		// YAML maps with a non-string key can still contain core option keys.
		for k, v := range x {
			key, _ := k.(string)
			if unsafeField(key, v) {
				return true
			}
		}
	case []any:
		for _, v := range x {
			if unsafeOption(v) {
				return true
			}
		}
	}
	return false
}

func unsafeField(key string, value any) bool {
	key = optionKey(key)
	if strings.Contains(key, "path") && key != "path" {
		return true
	}
	switch key {
	case "ca", "certificate", "private-key", "interface-name", "routing-mark":
		return true
	}
	return unsafeOption(value)
}

// Route returns the actual hops from entry to exit. Explicit UI chains override
// dialers at runtime without modifying subscription nodes or their credentials.
func (s Store) Route() ([]string, error) {
	if _, ok := s.Find(s.Selected); !ok {
		return nil, errors.New("请先选择有效的最终出口")
	}
	if len(s.Chain) > 0 {
		if s.Chain[len(s.Chain)-1] != s.Selected {
			return nil, errors.New("代理链与最终出口不一致，请重新配置代理")
		}
		seen := map[string]bool{}
		for _, id := range s.Chain {
			if _, ok := s.Find(id); !ok {
				return nil, errors.New("代理链中的节点已被移除，请重新选择；原配置已保留")
			}
			if seen[id] {
				return nil, errors.New("代理链不能重复使用同一个节点")
			}
			seen[id] = true
		}
		return append([]string(nil), s.Chain...), nil
	}
	var reversed []string
	seen := map[string]bool{}
	for id := s.Selected; id != ""; {
		n, ok := s.Find(id)
		if !ok || seen[id] {
			return nil, errors.New("导入的代理链存在循环或缺失节点，请检查来源配置")
		}
		seen[id] = true
		reversed = append(reversed, id)
		id, _ = n.Config["dialer-proxy"].(string)
	}
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	return reversed, nil
}

// runtimeProxies 生成 proxies 列表：only 为 nil 时包含全部来源的全部节点，否则只含 only 里的节点。
// 显式代理链会改写各跳的 dialer-proxy。
func (s Store) runtimeProxies(only map[string]bool) ([]map[string]any, error) {
	dialers := map[string]string{}
	for i, id := range s.Chain {
		dialers[id] = ""
		if i > 0 {
			dialers[id] = s.Chain[i-1]
		}
	}
	proxies := []map[string]any{}
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if only != nil && !only[n.ID] {
				continue
			}
			config := make(map[string]any, len(n.Config))
			for key, value := range n.Config {
				config[key] = value
			}
			// Older stores may contain legacy headers accepted before normalization.
			if err := normalizeWebSocket(config); err != nil {
				return nil, fmt.Errorf("节点 %q：%w", n.Name, err)
			}
			if via, overridden := dialers[n.ID]; overridden {
				delete(config, "dialer-proxy")
				if via != "" {
					config["dialer-proxy"] = via
				}
			}
			proxies = append(proxies, config)
		}
	}
	return proxies, nil
}

func (s Store) Runtime(profile string) ([]byte, error) {
	if _, err := s.Route(); err != nil {
		return nil, err
	}
	proxies, err := s.runtimeProxies(nil)
	if err != nil {
		return nil, err
	}
	// Infrastructure DNS bootstraps only the core's server domains. Guest DNS
	// remains behind Cage Egress, and there is no host-system resolver fallback.
	dns := map[string]any{"enable": true, "ipv6": false, "use-hosts": false, "use-system-hosts": false, "default-nameserver": BootstrapDNSURLs(), "proxy-server-nameserver": BootstrapDNSURLs(), "nameserver": []string{"https://1.1.1.1/dns-query#" + Group}}
	config := map[string]any{"mixed-port": s.Port, "bind-address": "127.0.0.1", "allow-lan": false, "authentication": []string{"cage:" + s.Auth}, "skip-auth-prefixes": []string{}, "mode": "rule", "ipv6": false, "log-level": "warning", "find-process-mode": "off", "external-controller-unix": Socket(profile), "tun": map[string]any{"enable": false}, "dns": dns, "geo-auto-update": false, "profile": map[string]any{"store-selected": false}, "proxies": proxies, "proxy-groups": []any{map[string]any{"name": Group, "type": "select", "proxies": []string{s.Selected}}}, "rules": []string{"MATCH," + Group}}
	// Measure a request on the established connection rather than folding
	// protocol and TLS setup into the node's displayed HTTP latency.
	config["unified-delay"] = true
	return yaml.Marshal(config)
}

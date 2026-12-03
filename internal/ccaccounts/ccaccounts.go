// Package ccaccounts 是 Claude Code 的多账号（设计 10.5，G11）：每个账号一个数据目录，启动时用 CLAUDE_CONFIG_DIR 指定。
//
//   - “默认”账号总是存在：不设 CLAUDE_CONFIG_DIR 时的 ~/.claude 和 ~/.claude.json，不进记录、删不掉；
//   - 其他账号记在当前用户的 ~/Library/Application Support/ClaudeAbroad/claude-code-accounts.json（目录 0700、文件 0600，
//     原子写入）。应用（Swift，AbroadKit 的 CCAccounts.swift）读写同一份，两边的测试共用 testdata/ccaccounts 的样例；
//   - 只管目录和启动用的环境变量：不读、不复制、不导出登录凭证和钥匙串，不结束任何进程；
//   - 删除账号只删记录，不删数据目录；新建时可以从已有账号复制配置类的文件（不覆盖、跳过符号链接）。
//
// 拒绝的认证环境变量清单、账号目录 0700、拒绝符号链接，取自 claude-switcher MIT 时期的版本（提交 1d8103f7，
// Copyright (c) 2026 Claude Switcher Contributors，MIT，见 licenses/claude-switcher-MIT.txt），改写为 Go。
//
// 本包不执行外部命令、不联网（源码检查）；按账号执行命令在 cmd/abroad。
package ccaccounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"claude-abroad/internal/platform"
	"claude-abroad/internal/usererror"
)

// Version 是记录文件的格式版本。
const Version = 1

// DefaultName 是命令里指默认账号的名字（记录里的账号不能叫这个）。
const DefaultName = "default"

// EnvVar 是 Claude Code 选配置目录的环境变量。
const EnvVar = "CLAUDE_CONFIG_DIR"

// StoreRel 是记录文件相对家目录的位置。
const StoreRel = "Library/Application Support/ClaudeAbroad/claude-code-accounts.json"

// BlockingEnv 是会盖过各目录自己的登录、让账号分不开的环境变量（设计 10.5；清单取自 claude-switcher MIT 版本）。
var BlockingEnv = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY", "ANTHROPIC_PROFILE",
}

// CopyItems 是新建账号时可以从已有账号复制的配置类的项（文件或目录）。登录凭证、.claude.json、历史、缓存一概不在内。
var CopyItems = []string{"settings.json", "CLAUDE.md", "keybindings.json", "agents", "commands", "skills", "output-styles"}

// Account 是记录里的一个账号。Dir 是绝对路径；默认账号的 Dir 为空（不设 CLAUDE_CONFIG_DIR）。
type Account struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	Note    string `json:"note,omitempty"`
	Created string `json:"created,omitempty"`
	// Command 是应用里“在终端中打开”时运行的命令（空就是 claude；命令行不用它，只原样保留）。
	Command string `json:"command,omitempty"`
}

// IsDefault 说明是不是默认账号。
func (a Account) IsDefault() bool { return a.Dir == "" }

// File 是记录文件的内容。
type File struct {
	Version  int       `json:"version"`
	Accounts []Account `json:"accounts"`
	// DefaultCommand 是默认账号的 Command（默认账号不进 Accounts）。
	DefaultCommand string `json:"default_command,omitempty"`
	// ProxyBackups（v0.75）：应用里打开“经第四道联网”之前，账号 settings.json 的 env 里原有的代理变量
	// （键是小写的账号名，默认账号是 default），关掉时由应用还原。命令行不用它，只原样保留。
	ProxyBackups map[string]map[string]string `json:"proxy_backups,omitempty"`
}

// Store 是一个用户的账号记录。Home 是这个用户的家目录；Path 为空时用 Home 下的 StoreRel。
type Store struct {
	Home string
	Path string
}

func (s Store) path() string {
	if s.Path != "" {
		return s.Path
	}
	return filepath.Join(s.Home, StoreRel)
}

// DefaultAccount 是总是存在的默认账号。
func DefaultAccount() Account { return Account{Name: DefaultName} }

// Load 读记录；文件不存在时是空记录。
func (s Store) Load() (File, error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return File{Version: Version, Accounts: []Account{}}, nil
	}
	if err != nil {
		return File{}, usererror.Wrap("读取 Claude Code 账号记录", err, "检查 "+s.path()+" 的权限后重试。")
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, usererror.New("读取 Claude Code 账号记录", "文件不是有效的 JSON", "修正或移走 "+s.path()+" 后重试（数据目录不受影响）。", err)
	}
	if f.Version != Version {
		return File{}, usererror.New("读取 Claude Code 账号记录", fmt.Sprintf("格式版本是 %d，这个版本只认 %d", f.Version, Version), "升级 Claude 出国后重试。", nil)
	}
	if f.Accounts == nil {
		f.Accounts = []Account{}
	}
	return f, nil
}

// Save 原子写入记录（目录 0700、文件 0600）。
func (s Store) Save(f File) error {
	f.Version = Version
	if f.Accounts == nil {
		f.Accounts = []Account{}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := filepath.Dir(s.path())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查 "+dir+" 的权限后重试。")
	}
	tmp, err := os.CreateTemp(dir, ".claude-code-accounts-*")
	if err != nil {
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查 "+dir+" 的权限后重试。")
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查磁盘空间后重试。")
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查 "+dir+" 的权限后重试。")
	}
	if err := tmp.Close(); err != nil {
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查磁盘空间后重试。")
	}
	if err := os.Rename(name, s.path()); err != nil {
		return usererror.Wrap("保存 Claude Code 账号记录", err, "检查 "+dir+" 的权限后重试。")
	}
	return nil
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// ValidName 检查账号名字。
func ValidName(name string) error {
	if !nameRE.MatchString(name) {
		return usererror.New("添加 Claude Code 账号", "名字只能是 1–32 个字母、数字、- 或 _", "换一个名字后重试。", nil)
	}
	if strings.EqualFold(name, DefaultName) {
		return usererror.New("添加 Claude Code 账号", "default 是默认账号的名字", "换一个名字后重试。", nil)
	}
	return nil
}

// ExpandDir 把用户给的目录换成绝对路径（~ 展开、清理）；空串时用 ~/.claude-<名字>。
func ExpandDir(home, name, dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = filepath.Join(home, ".claude-"+name)
	}
	if dir == "~" {
		dir = home
	} else if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		return "", usererror.New("添加 Claude Code 账号", "数据目录要写绝对路径（可以用 ~ 开头）", "改成绝对路径后重试。", nil)
	}
	return filepath.Clean(dir), nil
}

// Find 按名字找账号（不分大小写；default 是默认账号）。
func (f File) Find(name string) (Account, bool) {
	if strings.EqualFold(name, DefaultName) {
		return DefaultAccount(), true
	}
	for _, a := range f.Accounts {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return Account{}, false
}

// All 是默认账号在前、其余按名字排序的全部账号。
func (f File) All() []Account {
	out := append([]Account{DefaultAccount()}, f.Accounts...)
	sort.SliceStable(out[1:], func(i, j int) bool { return strings.ToLower(out[1+i].Name) < strings.ToLower(out[1+j].Name) })
	return out
}

// within 说明 p 是不是等于 dir 或在 dir 里面。
func within(p, dir string) bool {
	if p == dir {
		return true
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// AddOptions 是新建账号的参数。CopyFrom 为空表示不复制；"default" 是默认账号。
type AddOptions struct {
	Name, Dir, Note, CopyFrom string
	Now                       time.Time
}

// AddResult 是新建的结果：账号、是否新建了目录、复制了哪些项。
type AddResult struct {
	Account Account
	Created bool
	Copied  []string
}

// Add 新建账号：检查名字和目录，建目录（0700），可选复制配置，写记录。目录检查失败时什么都不改。
func (s Store) Add(o AddOptions) (AddResult, error) {
	if err := ValidName(o.Name); err != nil {
		return AddResult{}, err
	}
	f, err := s.Load()
	if err != nil {
		return AddResult{}, err
	}
	if _, ok := f.Find(o.Name); ok {
		return AddResult{}, usererror.New("添加 Claude Code 账号", "已经有叫 "+o.Name+" 的账号", "换一个名字后重试。", nil)
	}
	dir, err := ExpandDir(s.Home, o.Name, o.Dir)
	if err != nil {
		return AddResult{}, err
	}
	if dir == filepath.Clean(s.Home) || within(s.Home, dir) {
		return AddResult{}, usererror.New("添加 Claude Code 账号", "数据目录不能是家目录或它的上级", "换一个目录后重试。", nil)
	}
	def := filepath.Join(s.Home, ".claude")
	if within(dir, def) || within(def, dir) {
		return AddResult{}, usererror.New("添加 Claude Code 账号", "数据目录不能是默认账号的 ~/.claude，也不能和它互相包含", "换一个目录后重试。", nil)
	}
	for _, a := range f.Accounts {
		if within(dir, a.Dir) || within(a.Dir, dir) {
			return AddResult{}, usererror.New("添加 Claude Code 账号", "数据目录和账号 "+a.Name+" 的目录相同或互相包含", "换一个目录后重试。", nil)
		}
	}
	var src string
	if o.CopyFrom != "" {
		from, ok := f.Find(o.CopyFrom)
		if !ok {
			return AddResult{}, usererror.New("添加 Claude Code 账号", "没有叫 "+o.CopyFrom+" 的账号可以复制配置", "用 abroad cc-account ls 看看有哪些账号。", nil)
		}
		src = ConfigDir(s.Home, from)
	}
	created, err := ensureDir(dir)
	if err != nil {
		return AddResult{}, err
	}
	res := AddResult{Created: created}
	if src != "" {
		res.Copied, err = CopyConfig(src, dir)
		if err != nil {
			return AddResult{}, err
		}
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	res.Account = Account{Name: o.Name, Dir: dir, Note: strings.TrimSpace(o.Note), Created: now.UTC().Format(time.RFC3339)}
	f.Accounts = append(f.Accounts, res.Account)
	if err := s.Save(f); err != nil {
		return AddResult{}, err
	}
	return res, nil
}

// ensureDir：已存在时必须是自己的目录、不是符号链接；不存在就建（0700）。返回是否新建。
func ensureDir(dir string) (bool, error) {
	fi, err := os.Lstat(dir)
	switch {
	case err == nil:
		if fi.Mode()&fs.ModeSymlink != 0 {
			return false, usererror.New("添加 Claude Code 账号", dir+" 是符号链接", "换一个真实的目录后重试。", nil)
		}
		if !fi.IsDir() {
			return false, usererror.New("添加 Claude Code 账号", dir+" 已经存在，而且不是目录", "换一个目录后重试。", nil)
		}
		if !ownedByMe(fi) {
			return false, usererror.New("添加 Claude Code 账号", dir+" 不属于当前用户", "换一个自己的目录后重试。", nil)
		}
		return false, nil
	case errors.Is(err, fs.ErrNotExist):
		parent := filepath.Dir(dir)
		if pfi, perr := os.Lstat(parent); perr == nil && pfi.Mode()&fs.ModeSymlink != 0 {
			return false, usererror.New("添加 Claude Code 账号", "上级目录 "+parent+" 是符号链接", "换一个真实的目录后重试。", nil)
		}
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return false, usererror.Wrap("添加 Claude Code 账号", err, "检查 "+parent+" 的权限后重试。")
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return false, usererror.Wrap("添加 Claude Code 账号", err, "检查 "+parent+" 的权限后重试。")
		}
		return true, nil
	default:
		return false, usererror.Wrap("添加 Claude Code 账号", err, "检查 "+dir+" 的权限后重试。")
	}
}

// CopyConfig 把 CopyItems 里 src 有、dst 没有的项复制过去（目标已有的不覆盖，符号链接跳过）。返回复制了的项。
func CopyConfig(src, dst string) ([]string, error) {
	var copied []string
	for _, item := range CopyItems {
		from, to := filepath.Join(src, item), filepath.Join(dst, item)
		fi, err := os.Lstat(from)
		if err != nil || fi.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := copyTree(from, to); err != nil {
			return copied, usererror.Wrap("复制 "+item, err, "检查 "+src+" 和 "+dst+" 的权限后重试（已复制的项保留）。")
		}
		copied = append(copied, item)
	}
	return copied, nil
}

// copyTree 复制一个文件或目录（只复制普通文件和目录，符号链接和特殊文件跳过；权限只保留属主部分）。
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		target := filepath.Join(to, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.Mkdir(target, 0o700)
		case info.Mode().IsRegular():
			return copyFile(p, target, info.Mode().Perm()&0o700|0o600)
		default:
			return nil
		}
	})
}

func copyFile(from, to string, perm fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Remove 删记录（不删数据目录）；默认账号删不掉。返回被删的账号。
func (s Store) Remove(name string) (Account, error) {
	if strings.EqualFold(name, DefaultName) {
		return Account{}, usererror.New("删除 Claude Code 账号", "默认账号删不掉", "它就是 ~/.claude，不需要删除。", nil)
	}
	f, err := s.Load()
	if err != nil {
		return Account{}, err
	}
	for i, a := range f.Accounts {
		if strings.EqualFold(a.Name, name) {
			f.Accounts = append(f.Accounts[:i], f.Accounts[i+1:]...)
			return a, s.Save(f)
		}
	}
	return Account{}, usererror.New("删除 Claude Code 账号", "没有叫 "+name+" 的账号", "用 abroad cc-account ls 看看有哪些账号。", nil)
}

// SetNote 改备注（默认账号没有备注）。
func (s Store) SetNote(name, note string) (Account, error) {
	f, err := s.Load()
	if err != nil {
		return Account{}, err
	}
	for i, a := range f.Accounts {
		if strings.EqualFold(a.Name, name) {
			f.Accounts[i].Note = strings.TrimSpace(note)
			return f.Accounts[i], s.Save(f)
		}
	}
	return Account{}, usererror.New("修改备注", "没有叫 "+name+" 的账号（默认账号没有备注）", "用 abroad cc-account ls 看看有哪些账号。", nil)
}

// ConfigDir 是账号实际的配置目录（默认账号是 ~/.claude）。
func ConfigDir(home string, a Account) string {
	if a.IsDefault() {
		return filepath.Join(home, ".claude")
	}
	return a.Dir
}

// stateFile 是账号的 .claude.json（默认账号在家目录下，其余在数据目录里）。
func stateFile(home string, a Account) string {
	if a.IsDefault() {
		return filepath.Join(home, ".claude.json")
	}
	return filepath.Join(a.Dir, ".claude.json")
}

// LoginEmail 只读 .claude.json 里 oauthAccount.emailAddress（读不到、没有时为空）。不碰凭证和钥匙串。
func LoginEmail(home string, a Account) string {
	b, err := os.ReadFile(stateFile(home, a))
	if err != nil {
		return ""
	}
	var v struct {
		OAuthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.OAuthAccount.EmailAddress
}

// Blocking 返回 environ 里设了值的 BlockingEnv（按清单顺序）。
func Blocking(environ []string) []string {
	set := map[string]bool{}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if ok && v != "" {
			set[k] = true
		}
	}
	var out []string
	for _, k := range BlockingEnv {
		if set[k] {
			out = append(out, k)
		}
	}
	return out
}

// RunEnv 是按账号执行命令时的环境：去掉原有的 CLAUDE_CONFIG_DIR，不是默认账号时设成账号的目录。
func RunEnv(environ []string, a Account) []string {
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if k, _, _ := strings.Cut(kv, "="); k == EnvVar {
			continue
		}
		out = append(out, kv)
	}
	if !a.IsDefault() {
		out = append(out, EnvVar+"="+a.Dir)
	}
	return out
}

// ShellQuote 用单引号包起来（给用户复制到 shell 的命令用）。
func ShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// EnvLine 是 abroad cc-account env 打印的一行。
func EnvLine(a Account) string {
	if a.IsDefault() {
		return "unset " + EnvVar
	}
	return "export " + EnvVar + "=" + ShellQuote(a.Dir)
}

// DefaultCommand 是账号没有记录命令时运行的。
const DefaultCommand = "claude"

// CommandFor 是这个账号记录的运行命令（默认账号的在文件顶层；没有就是 claude）。
func (f File) CommandFor(a Account) string {
	c := a.Command
	if a.IsDefault() {
		c = f.DefaultCommand
	}
	if c == "" {
		return DefaultCommand
	}
	return c
}

// LaunchCommand 是用这个账号运行 command 的一行命令（默认账号不设变量）。
func LaunchCommand(a Account, command string) string {
	if a.IsDefault() {
		return command
	}
	return EnvVar + "=" + ShellQuote(a.Dir) + " " + command
}

// ownedByMe 说明文件属于当前用户（取不到属主时按不属于）。
func ownedByMe(fi fs.FileInfo) bool {
	uid, err := platform.FileOwner(fi)
	return err == nil && uid == os.Getuid()
}

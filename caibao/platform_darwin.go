// macOS 专用实现：后台进程、信号转发、终端判断、进程快照、/etc/resolver。
// Windows 对应实现见 platform_windows.go。
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	exeSuffix = ""
	// /etc/resolver 可以指定端口；macOS 10.14 起普通用户也能监听 1024 以下端口
	defaultDNSListen = "127.0.0.1:53"
	// PowerShell 代理 hook 只在 Windows 上需要
	psProxyHookSupported = false
	resolverDir          = "/etc/resolver"
)

// macOS 环境变量名区分大小写：HTTPS_PROXY 和 https_proxy 是两个变量，都要设
func envKeyEqual(a, b string) bool { return a == b }

// ---- 后台进程 ----

// 新会话（setsid）里启动，不随终端/编辑器关闭而收到 SIGHUP；stdio 接 /dev/null
func spawnDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// 不能原地改写正在运行的可执行文件（会让运行中的进程崩溃）：写临时文件再改名替换
func replaceFile(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func waitProcessExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ---- 子进程跟随退出 ----
// macOS 没有 Job Object：Ctrl+C 由终端发给整个前台进程组；SIGTERM/SIGHUP 由 run() 转发给 claude

var childForwardSignals = []os.Signal{syscall.SIGTERM, syscall.SIGHUP}

type childGuard struct{}

func newChildGuard(bool) childGuard { return childGuard{} }
func (childGuard) attach(int)       {}

// ---- 诊断（diag.go）----

func isConsole(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TIOCGETA)
	return err == nil
}

// 父进程退出后自己会被过继（ppid 变化），轮询发现时记一行
func watchParent(stop <-chan struct{}) {
	ppid := os.Getppid()
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if os.Getppid() != ppid {
					logLine("父进程 %d 已退出", ppid)
					return
				}
			}
		}
	}()
}

func snapshotProcesses() map[uint32]procInfo {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	m := make(map[uint32]procInfo, len(kps))
	for i := range kps {
		p := &kps[i]
		m[uint32(p.Proc.P_pid)] = procInfo{uint32(p.Eproc.Ppid), unix.ByteSliceToString(p.Proc.P_comm[:])}
	}
	return m
}

// ---- 用户环境变量 ----

// macOS 没有 Windows 那种持久的用户环境变量表
func userEnv(string) string { return "" }

// ---- 权限 ----

func isElevated() bool { return os.Geteuid() == 0 }

// ---- 本机 DNS 规则：/etc/resolver/<域名> ----

const dnsNeedAdmin = `改 /etc/resolver 要管理员权限：运行 sudo "$(command -v caibao)" dns on|off`

// 文件第一行是这个标记的才是 caibao 写的，删除时只删这些
const resolverMarker = "# " + nrptComment

// 删掉 caibao 写的 resolver 文件；on=true 时再给 domains 各写一个指向本地 DNS 的文件
func dnsApply(on bool, domains []string) error {
	if err := removeCaibaoResolvers(); err != nil {
		return err
	}
	if on {
		host, port, err := net.SplitHostPort(dnsListenAddr())
		if err != nil {
			return fmt.Errorf("dns_listen 格式不对：%s", dnsListenAddr())
		}
		if err := os.MkdirAll(resolverDir, 0o755); err != nil {
			return err
		}
		body := fmt.Sprintf("%s：Claude 域名交给 caibao 本地 DNS（caibao dns off 删除）\nnameserver %s\nport %s\n", resolverMarker, host, port)
		for _, d := range domains {
			p := filepath.Join(resolverDir, d)
			if b, err := os.ReadFile(p); err == nil && !strings.HasPrefix(string(b), resolverMarker) {
				return fmt.Errorf("%s 已存在且不是 caibao 写的，没有覆盖", p)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				return err
			}
		}
	}
	// 清系统 DNS 缓存；失败不影响规则本身
	exec.Command("dscacheutil", "-flushcache").Run()
	exec.Command("killall", "-HUP", "mDNSResponder").Run()
	return nil
}

func removeCaibaoResolvers() error {
	names, err := dnsRules()
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := os.Remove(filepath.Join(resolverDir, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// 当前 caibao 接管的域名（/etc/resolver 下带标记的文件名）
func dnsRules() ([]string, error) {
	ents, err := os.ReadDir(resolverDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败：%v", resolverDir, err)
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(resolverDir, e.Name())); err == nil && strings.HasPrefix(string(b), resolverMarker) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

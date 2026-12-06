// Windows 专用实现：后台进程、Job Object、控制台判断、进程快照、注册表环境变量、NRPT。
// macOS 对应实现见 platform_darwin.go。
package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	exeSuffix        = ".exe"
	defaultDNSListen = "127.0.0.1:53" // NRPT 只能指向 53 端口
	parentSync       = 0x00100000     // SYNCHRONIZE（等父进程、等旧 Agent 退出都用它）
	// PowerShell 5.1 的 Invoke-RestMethod 不认 HTTPS_PROXY，需要 PreToolUse hook（见 ps_proxy.go）
	psProxyHookSupported = true
)

// Windows 环境变量名不区分大小写
func envKeyEqual(a, b string) bool { return strings.EqualFold(a, b) }

// ---- 后台进程 ----

func spawnDetached(exe string, args ...string) error {
	const (
		detachedProcess        = 0x00000008
		createNewProcessGroup  = 0x00000200
		createBreakawayFromJob = 0x01000000
	)
	start := func(flags uint32) error {
		cmd := exec.Command(exe, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	// 后台常驻，不随 Cursor/终端一起被结束；所在 Job 不允许脱离时退一步不带 breakaway
	if err := start(detachedProcess | createNewProcessGroup | createBreakawayFromJob); err != nil {
		return start(detachedProcess | createNewProcessGroup)
	}
	return nil
}

// 运行中的 exe 不能被改名覆盖，只能在没被占用时直接写
func replaceFile(path string, b []byte) error { return os.WriteFile(path, b, 0o755) }

func waitProcessExit(pid int, timeout time.Duration) {
	p, err := syscall.OpenProcess(parentSync, false, uint32(pid))
	if err != nil {
		return // 已经退出了
	}
	defer syscall.CloseHandle(p)
	syscall.WaitForSingleObject(p, uint32(timeout.Milliseconds()))
}

// ---- 子进程跟随退出：Job Object ----
// caibao 一退出（被 Cursor 结束、窗口关闭），claude 和它开的子进程一起结束，不留孤儿

// 除 Ctrl+C 外要转发给子进程的信号（Windows 没有）
var childForwardSignals []os.Signal

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObject    = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJob  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob = kernel32.NewProc("AssignProcessToJobObject")
)

type jobExtendedLimitInfo struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
	IoInfo                  [6]uint64
	ProcessMemoryLimit      uintptr
	JobMemoryLimit          uintptr
	PeakProcessMemoryUsed   uintptr
	PeakJobMemoryUsed       uintptr
}

type childGuard syscall.Handle

func newChildGuard(enabled bool) childGuard {
	if !enabled {
		return 0
	}
	h, _, _ := procCreateJobObject.Call(0, 0)
	if h == 0 {
		return 0
	}
	const jobObjectExtendedLimitInformation = 9
	const jobObjectLimitKillOnJobClose = 0x2000
	info := jobExtendedLimitInfo{LimitFlags: jobObjectLimitKillOnJobClose}
	r, _, _ := procSetInformationJob.Call(h, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if r == 0 {
		syscall.CloseHandle(syscall.Handle(h))
		return 0
	}
	return childGuard(h)
}

func (g childGuard) attach(pid int) {
	if g == 0 {
		return
	}
	const processSetQuota, processTerminate = 0x0100, 0x0001
	p, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(p)
	procAssignProcessToJob.Call(uintptr(g), uintptr(p))
}

// ---- 诊断（diag.go）----

func isConsole(f *os.File) bool {
	var m uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &m) == nil
}

// 父进程（编辑器扩展进程或终端）退出时记一行
func watchParent(stop <-chan struct{}) {
	ppid := os.Getppid()
	h, err := syscall.OpenProcess(parentSync, false, uint32(ppid))
	if err != nil {
		logLine("无法监视父进程 %d：%v", ppid, err)
		return
	}
	go func() {
		defer syscall.CloseHandle(h)
		for {
			r, _ := syscall.WaitForSingleObject(h, 500)
			if r == syscall.WAIT_OBJECT_0 {
				logLine("父进程 %d 已退出", ppid)
				return
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
}

func snapshotProcesses() map[uint32]procInfo {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(h)
	m := map[uint32]procInfo{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		m[e.ProcessID] = procInfo{e.ParentProcessID, syscall.UTF16ToString(e.ExeFile[:])}
	}
	return m
}

// ---- 用户环境变量 ----

// 读 HKCU\Environment 里的值（Windows 不区分大小写）
func userEnv(name string) string {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, syscall.StringToUTF16Ptr("Environment"), 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	var typ, n uint32
	np := syscall.StringToUTF16Ptr(name)
	if syscall.RegQueryValueEx(k, np, nil, &typ, nil, &n) != nil || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if syscall.RegQueryValueEx(k, np, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// ---- 权限 ----

func isElevated() bool {
	p, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var t syscall.Token
	if syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &t) != nil {
		return false
	}
	defer t.Close()
	var elevated, n uint32
	const tokenElevation = 20
	err = syscall.GetTokenInformation(t, tokenElevation, (*byte)(unsafe.Pointer(&elevated)), 4, &n)
	return err == nil && elevated != 0
}

// ---- 本机 DNS 规则：NRPT ----

const dnsNeedAdmin = "改 NRPT 规则要管理员权限：以管理员身份打开 PowerShell 再运行"

// 删掉 caibao 的 NRPT 规则；on=true 时再给 domains 加上指向本地 DNS 的规则
func dnsApply(on bool, domains []string) error {
	script := `$ErrorActionPreference = 'Stop'
Get-DnsClientNrptRule | Where-Object Comment -eq '` + nrptComment + `' | Remove-DnsClientNrptRule -Force
`
	if on {
		host, port, err := net.SplitHostPort(dnsListenAddr())
		if err != nil || port != "53" {
			return fmt.Errorf("NRPT 只能指向 53 端口，dns_listen 现在是 %s", dnsListenAddr())
		}
		var ns []string
		for _, d := range domains {
			ns = append(ns, "'"+d+"'", "'."+d+"'")
		}
		script += fmt.Sprintf("Add-DnsClientNrptRule -Namespace @(%s) -NameServers '%s' -Comment '%s' | Out-Null\n",
			strings.Join(ns, ","), host, nrptComment)
	}
	script += "Clear-DnsClientCache\n"
	if out, err := powershell(script); err != nil {
		return fmt.Errorf("PowerShell 失败：%v\n%s", err, out)
	}
	return nil
}

// 当前 caibao 接管的域名
func dnsRules() ([]string, error) {
	out, err := powershell(`Get-DnsClientNrptRule | Where-Object Comment -eq '` + nrptComment + `' | ForEach-Object { $_.Namespace -join ',' }`)
	if err != nil {
		return nil, fmt.Errorf("读取 NRPT 失败：%v", err)
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(out), ",", " ")), nil
}

func powershell(script string) (string, error) {
	out, err := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	return string(out), err
}

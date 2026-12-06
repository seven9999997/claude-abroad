// Agent 作为 Windows 服务运行：开机自动启动，异常退出后由服务管理器重新拉起。
//
//   - caibao service install    安装/更新服务并启动（需要管理员）；授予当前用户启停权限
//   - caibao service uninstall  停止并删除服务（需要管理员）
//   - caibao service            查看服务状态
//
// 服务以 LocalSystem 运行 caibao-agent.exe __service，配置和日志仍在 caibao.exe 所在目录。
// 装了服务后，start/stop/restart 都通过服务管理器进行，普通权限即可（安装时已授权）。
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	svcName        = "caibao-agent"
	svcDisplayName = "caibao Agent"
	svcDescription = "caibao 本地代理（Claude 独立线路），把 127.0.0.1 上的代理连接经 TLS 隧道交给 VPS 上的 caibao-relay"
	// 普通用户对服务的权限：查询、启动、停止（不含修改配置和删除）
	svcUserRights = "CCLCSWRPWPDTLOCRRC"
)

// ---- 服务进程 ----

type agentService struct{}

// caibao-agent.exe __service：由服务管理器启动
func runAgentService() int {
	if err := svc.Run(svcName, agentService{}); err != nil {
		fmt.Fprintf(os.Stderr, "caibao: 只能由服务管理器启动（%v）\n", err)
		return 1
	}
	return 0
}

func (agentService) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	stop := make(chan struct{})
	done := make(chan int, 1)
	go func() { done <- serveAgent(stop) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				close(stop)
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				return false, 0
			}
		case code := <-done:
			// Agent 自己退出：监听失败等返回非 0，服务管理器按恢复设置重新拉起
			return false, uint32(code)
		}
	}
}

// ---- 普通权限下控制服务 ----

// 打开已安装的服务；没装返回 nil, nil
func openAgentService(access uint32) (*mgr.Service, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(scm)
	h, err := windows.OpenService(scm, windows.StringToUTF16Ptr(svcName), access)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &mgr.Service{Name: svcName, Handle: h}, nil
}

func serviceInstalled() bool {
	s, err := openAgentService(windows.SERVICE_QUERY_STATUS)
	if s != nil {
		s.Close()
	}
	return s != nil || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func startService() error {
	s, err := openAgentService(windows.SERVICE_START | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败：%v", svcName, err)
	}
	if s == nil {
		return fmt.Errorf("服务 %s 没有安装", svcName)
	}
	defer s.Close()
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("启动服务 %s 失败：%v", svcName, err)
	}
	return nil
}

func stopService() error {
	s, err := openAgentService(windows.SERVICE_STOP | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败：%v", svcName, err)
	}
	if s == nil {
		return fmt.Errorf("服务 %s 没有安装", svcName)
	}
	defer s.Close()
	return stopAndWait(s)
}

func stopAndWait(s *mgr.Service) error {
	if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return fmt.Errorf("停止服务 %s 失败：%v", svcName, err)
	}
	for i := 0; i < 100; i++ {
		q, err := s.Query()
		if err != nil {
			return err
		}
		if q.State == svc.Stopped {
			if q.ProcessId != 0 {
				waitProcessExit(int(q.ProcessId), 3*time.Second)
			}
			// 进程退出后 caibao-agent.exe 才能被覆盖
			time.Sleep(200 * time.Millisecond)
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("服务 %s 10 秒内没有停止", svcName)
}

// ---- caibao service 子命令 ----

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

func requireAdmin() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("需要管理员权限：用“以管理员身份运行”打开 PowerShell 再执行")
	}
	return nil
}

func installService() error {
	if err := requireAdmin(); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败：%v", err)
	}
	defer m.Disconnect()

	// 先停掉正在运行的 Agent（旧服务或用户会话里的后台进程），才能覆盖 caibao-agent.exe
	s, err := m.OpenService(svcName)
	if err == nil {
		if err := stopAndWait(s); err != nil {
			s.Close()
			return err
		}
	} else if _, herr := healthCheck(); herr == nil {
		if err := stopAgentProcess(); err != nil {
			return fmt.Errorf("停止正在运行的 Agent 失败：%v", err)
		}
	}
	exe := copyAgentExe()

	conf := mgr.Config{
		DisplayName: svcDisplayName,
		Description: svcDescription,
		StartType:   mgr.StartAutomatic,
	}
	if s == nil {
		if s, err = m.CreateService(svcName, exe, conf, "__service"); err != nil {
			return fmt.Errorf("创建服务失败：%v", err)
		}
		fmt.Println("已创建服务", svcName)
	} else {
		cur, err := s.Config()
		if err != nil {
			s.Close()
			return err
		}
		cur.BinaryPathName = fmt.Sprintf(`"%s" __service`, exe)
		cur.DisplayName, cur.Description, cur.StartType = conf.DisplayName, conf.Description, conf.StartType
		if err := s.UpdateConfig(cur); err != nil {
			s.Close()
			return fmt.Errorf("更新服务配置失败：%v", err)
		}
		fmt.Println("已更新服务", svcName)
	}
	defer s.Close()

	// 异常退出 5 秒后重新拉起；Agent 自己以非 0 退出也算
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 86400); err != nil {
		return fmt.Errorf("设置服务恢复策略失败：%v", err)
	}
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return fmt.Errorf("设置服务恢复策略失败：%v", err)
	}
	if err := grantServiceControl(s); err != nil {
		return fmt.Errorf("授予当前用户启停权限失败：%v", err)
	}
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("启动服务失败：%v", err)
	}
	if err := waitAgentHealthy(); err != nil {
		return err
	}
	fmt.Println("服务已启动，开机自动运行")
	return nil
}

// 默认 DACL 之外，给当前用户加上查询/启动/停止权限，普通（未提权）终端里也能 caibao restart
func grantServiceControl(s *mgr.Service) error {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sddl := "D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)" +
		"(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)" +
		"(A;;" + svcUserRights + ";;;" + u.User.Sid.String() + ")"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(s.Handle, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func uninstallService() error {
	if err := requireAdmin(); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败：%v", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(svcName)
	if err != nil {
		fmt.Println("服务", svcName, "没有安装")
		return nil
	}
	defer s.Close()
	if err := stopAndWait(s); err != nil {
		return err
	}
	if err := s.Delete(); err != nil {
		return fmt.Errorf("删除服务失败：%v", err)
	}
	fmt.Println("已删除服务", svcName, "（之后运行 caibao 命令时，Agent 会按需在后台启动）")
	return nil
}

func printServiceStatus() error {
	s, err := openAgentService(windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败：%v", svcName, err)
	}
	if s == nil {
		fmt.Println("服务：未安装（安装：管理员 PowerShell 运行 caibao service install）")
		return nil
	}
	defer s.Close()
	q, err := s.Query()
	if err != nil {
		return err
	}
	state := map[svc.State]string{
		svc.Stopped: "已停止", svc.StartPending: "正在启动", svc.StopPending: "正在停止",
		svc.Running: "运行中", svc.ContinuePending: "正在继续", svc.PausePending: "正在暂停", svc.Paused: "已暂停",
	}[q.State]
	start := "?"
	if c, err := s.Config(); err == nil {
		start = map[uint32]string{mgr.StartAutomatic: "开机自动", mgr.StartManual: "手动", mgr.StartDisabled: "已禁用"}[c.StartType]
		fmt.Printf("服务：%s  %s  启动类型：%s  PID %d\n  %s\n", svcName, state, start, q.ProcessId, c.BinaryPathName)
		return nil
	}
	fmt.Printf("服务：%s  %s  PID %d\n", svcName, state, q.ProcessId)
	return nil
}

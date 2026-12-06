// 诊断：claude 异常退出时把现场记全，写进 caibaorun.log。
//
//   - 子进程 stderr 全量记录；stdin/stdout 只在内存里保留最后 16KB，异常退出时才写出
//     （编辑器和 claude 之间的 JSON 消息，能看出退出前编辑器有没有发结束/中断类消息）
//   - 编辑器关闭 stdin、stdout 写不进去、父进程退出、收到 Ctrl+C：发生时立刻记一行
//   - 网卡变化：每秒检查一次，变化时记录，并重新测一次代理
//   - 全系统进程启动/结束：每 250ms 对比一次快照，异常退出时写出最后 30 秒（能看到 taskkill 之类的进程）
//
// 终端里交互运行时（stdin/stdout 是控制台）不接管 stdio，否则 claude 会以为自己不在终端里。
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	tailSize     = 16 << 10
	eventKeep    = 30 * time.Second
	procInterval = 250 * time.Millisecond
	netInterval  = time.Second
)

var logMu sync.Mutex

// 只保留最后 max 字节
type tailBuf struct {
	mu  sync.Mutex
	b   []byte
	max int
}

func (t *tailBuf) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.b = append(t.b, p...)
	if len(t.b) > t.max {
		t.b = append([]byte(nil), t.b[len(t.b)-t.max:]...)
	}
	t.mu.Unlock()
	return len(p), nil
}

func (t *tailBuf) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

// 带时间的事件，只保留最近 eventKeep
type eventRing struct {
	mu sync.Mutex
	ev []struct {
		t time.Time
		s string
	}
}

func (r *eventRing) add(format string, a ...any) {
	now := time.Now()
	r.mu.Lock()
	r.ev = append(r.ev, struct {
		t time.Time
		s string
	}{now, fmt.Sprintf(format, a...)})
	i := 0
	for i < len(r.ev) && now.Sub(r.ev[i].t) > eventKeep {
		i++
	}
	r.ev = r.ev[i:]
	r.mu.Unlock()
}

func (r *eventRing) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.ev))
	for i, e := range r.ev {
		out[i] = e.t.Format("15:04:05.000") + " " + e.s
	}
	return out
}

// 子进程 stderr：写日志（加锁，和 logLine 不交错）再写原 stderr
type stderrTee struct{}

func (stderrTee) Write(p []byte) (int, error) {
	logMu.Lock()
	runLog.Write(p)
	logMu.Unlock()
	return os.Stderr.Write(p)
}

// 子进程 stdout：进 tail，再写原 stdout；第一次写失败时记一行（编辑器那头关了管道）
type stdoutTee struct {
	tail   *tailBuf
	failed sync.Once
}

func (s *stdoutTee) Write(p []byte) (int, error) {
	s.tail.Write(p)
	n, err := os.Stdout.Write(p)
	if err != nil {
		s.failed.Do(func() { logLine("写 stdout 失败（编辑器关闭了读端？）：%v", err) })
	}
	return n, err
}

// 编辑器 → claude 的 stdin：复制过去并进 tail，读到 EOF/出错时记一行
func pumpStdin(w io.WriteCloser, tail *tailBuf) {
	n, err := io.Copy(w, io.TeeReader(os.Stdin, tail))
	if err == nil {
		logLine("stdin 被父进程关闭（EOF），共转发 %d 字节", n)
	} else {
		logLine("stdin 转发中断：%v（已转发 %d 字节）", err, n)
	}
	w.Close()
}

type procInfo struct {
	ppid uint32
	name string
}

// 全系统进程启动/结束进事件环
func watchProcesses(stop <-chan struct{}, ring *eventRing) {
	prev := snapshotProcesses()
	t := time.NewTicker(procInterval)
	go func() {
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			cur := snapshotProcesses()
			if cur == nil {
				continue
			}
			for pid, p := range cur {
				if _, ok := prev[pid]; !ok {
					ring.add("进程启动 %s pid=%d ppid=%d(%s)", p.name, pid, p.ppid, cur[p.ppid].name)
				}
			}
			for pid, p := range prev {
				if _, ok := cur[pid]; !ok {
					ring.add("进程结束 %s pid=%d ppid=%d", p.name, pid, p.ppid)
				}
			}
			prev = cur
		}
	}()
}

// 网卡名 → "up/down 地址..."
func snapshotNetwork() map[string]string {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		state := "down"
		if ifc.Flags&net.FlagUp != 0 {
			state = "up"
		}
		var addrs []string
		if as, err := ifc.Addrs(); err == nil {
			for _, a := range as {
				addrs = append(addrs, a.String())
			}
		}
		sort.Strings(addrs)
		m[ifc.Name] = state + " " + strings.Join(addrs, ",")
	}
	return m
}

// 网卡变化时立刻记一行，并重测代理
func watchNetwork(stop <-chan struct{}, ring *eventRing) {
	prev := snapshotNetwork()
	t := time.NewTicker(netInterval)
	go func() {
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			cur := snapshotNetwork()
			if cur == nil {
				continue
			}
			var diffs []string
			for name, s := range cur {
				if old, ok := prev[name]; !ok {
					diffs = append(diffs, fmt.Sprintf("新增 %s [%s]", name, s))
				} else if old != s {
					diffs = append(diffs, fmt.Sprintf("变化 %s [%s] → [%s]", name, old, s))
				}
			}
			for name, s := range prev {
				if _, ok := cur[name]; !ok {
					diffs = append(diffs, fmt.Sprintf("消失 %s [%s]", name, s))
				}
			}
			prev = cur
			if len(diffs) == 0 {
				continue
			}
			sort.Strings(diffs)
			msg := strings.Join(diffs, "；")
			logLine("网卡变化：%s", msg)
			ring.add("网卡变化：%s", msg)
			go func() {
				t0 := time.Now()
				ok := proxyOK()
				logLine("网卡变化后代理检查：ok=%v（%v）", ok, time.Since(t0).Round(time.Millisecond))
			}()
		}
	}()
}

// 异常退出时把内存里的现场写出来
func dumpDiag(ring *eventRing, stdinTail, stdoutTail *tailBuf) {
	logLine("======== 退出前 %v 内的事件（进程/网卡） ========", eventKeep)
	for _, l := range ring.lines() {
		logLine("  %s", l)
	}
	if stdinTail != nil {
		logLine("======== stdin 最后 %d 字节（编辑器 → claude） ========\n%s", tailSize, stdinTail.String())
	}
	if stdoutTail != nil {
		logLine("======== stdout 最后 %d 字节（claude → 编辑器） ========\n%s", tailSize, stdoutTail.String())
	}
	logLine("======== 现场结束 ========")
}

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-abroad/internal/api"
	"claude-abroad/internal/pf"
	"claude-abroad/internal/state"
	"claude-abroad/internal/usererror"
)

// 严格管控（设计 10.2 v0.76，用户 2026-12-02：“正式版再增加一个开关，来决定只要不在‘已启用’状态，它就会结束 Claude 进程、
// 锁住 Claude 的域名、拦掉 Anthropic 的地址段……这个开关需要2次确认”）。打开了启动管控的安装才有，默认关：
//   - 关：首次准备不做（不写解析锁），第三层不结束任何进程，回国（和回国中断后的恢复、卸载）不结束 Claude，回国后不加载
//     回国拦截。本机经别的线路运行的 Claude、Claude Code 照常；
//   - 开：v0.75 之前的行为（首次准备写解析锁、第三层、回国结束 Claude、回国拦截）。
//   - 不另存开关文件（不改落盘格式，原地升级照常）：开着 = 状态目录里有回国拦截的选择文件或首次准备的标记。打开先写选择文件
//     （“要开”），再做首次准备（写解析锁、写标记）；冲突时标记不写、启用被挡（同 v0.54）。关掉删解析锁（只删我们的）、
//     标记、选择文件，已回国时清掉回国拦截。v0.75 之前的安装两者都有，升级后仍是开。
//   - 发布构建遇到开发构建留下的“测试”选择文件（从开发安装原地升级成正式版）：启动时按关收拾一遍——不然发布构建会按真实的
//     地址段和域名接着管，一升级就断掉本机经别的线路运行的 Claude。
//   - 两个方向都要本人授权（敏感级别）；打开的“两次确认”在命令行和应用里做（--yes 只给经系统密码框执行的应用用）。

// StrictControlView 是 GET/PUT /v1/settings/strict-control 的应答，也是 status.strict_control。
type StrictControlView struct {
	Available bool     `json:"available"`       // 这次安装打开了启动管控（才有这个开关）
	On        bool     `json:"on"`              // 开着（要求开；首次准备可能还没完成，见 Done）
	Done      bool     `json:"done"`            // 开着且首次准备已完成（解析锁写好）
	Notes     []string `json:"notes,omitempty"` // 首次准备没完成的原因、这一次操作的说明
}

// StrictControlSetting 是 PUT 的请求体。
type StrictControlSetting struct {
	Enabled bool `json:"enabled"`
}

// StrictControlConsequences 是打开的后果（命令行两次确认前打印；应用文字表里有逐字相同的一份，测试对照）。
var StrictControlConsequences = []string{
	"只要不在“已启用”状态，这台 Mac 上的 Claude（桌面版、原生安装的 Claude Code）一启动就会被结束，回国时也会被结束。",
	"Claude 的域名只能经 Claude 出国解析，回国后解析不了。",
	"回国后，本机任何程序都连不上 Anthropic 登记的地址段，经本机别的代理线路、VPN 隧道运行的也一样。",
	"现在就是回国状态时，打开后马上生效：正在运行的 Claude 会被结束，正在用的 Claude Code 会话会断。",
}

// StrictControlOffNote 是关着时各层的说明。
const StrictControlOffNote = "未开启（严格管控关，默认）"

// StrictControlDevLeftoverNote 是发布构建收拾开发构建留下的管控时的事件说明。
const StrictControlDevLeftoverNote = "从开发构建升级：开发构建留下的严格管控（测试域名、测试段）已清掉，严格管控为关"

func (d *Daemon) strictAvailable() bool { return d.opts.Sys.FirstRun }

func (d *Daemon) strictFile(name string) string { return filepath.Join(d.opts.StateDir, name) }

func lexists(p string) bool { _, err := os.Lstat(p); return err == nil }

// strictOn：开着（要求开）。没打开启动管控、已卸载时为假。
func (d *Daemon) strictOn() bool {
	if !d.strictAvailable() || d.uninstalled() {
		return false
	}
	return lexists(d.strictFile(state.ReturnBlockSetFile)) || lexists(d.preparedMarker())
}

// strictKillOK：回国、回国中断后的恢复、卸载要不要结束 Claude。没打开启动管控的安装（M2–M5 的真机脚本）照旧结束。
func (d *Daemon) strictKillOK() bool { return !d.strictAvailable() || d.strictOn() }

// strictDevLeftover：发布构建里选择文件是“测试”（开发构建留下的）。
func (d *Daemon) strictDevLeftover() bool {
	if pf.DevBuild || !d.strictAvailable() || d.opts.Sys.PrepareTestOnly {
		return false
	}
	set, err := state.ReadReturnBlockSet(d.opts.StateDir)
	return err == nil && set == pf.SetTest
}

func (d *Daemon) strictView() StrictControlView {
	if !d.strictAvailable() {
		return StrictControlView{}
	}
	v := StrictControlView{Available: true, On: d.strictOn()}
	if v.On {
		if p := d.prepareSt.Load(); p != nil {
			v.Done = p.Done
			v.Notes = append(v.Notes, p.Notes...)
		}
	}
	return v
}

// strictControlOn 打开：写选择文件 → 首次准备（写解析锁、标记）→ 已回国时加载回国拦截。第三层按 strictOn 每轮自己判断。
func (d *Daemon) strictControlOn(ctx context.Context) error {
	d.strictMu.Lock()
	defer d.strictMu.Unlock()
	if d.uninstalling.Load() || d.uninstalled() {
		return ErrUninstalledOp
	}
	if d.strictOn() {
		d.tryPrepare()
		return nil
	}
	d.writeReturnBlockSet(true)
	if !lexists(d.strictFile(state.ReturnBlockSetFile)) {
		return usererror.New("打开严格管控", "记不下开关（回国拦截的选择文件写不进状态目录）", "什么都没有改。请重试。", nil)
	}
	d.prepareSt.Store(nil)
	ps := d.tryPrepare()
	d.checkResolverLock()
	d.events.Add("strict", "on", strings.Join(ps.Notes, "；"))
	if err := retryBusy(ctx, func() error { return d.m.ApplyReturnBlock(ctx) }); err != nil {
		d.events.Add("strict", "return_block_failed", err.Error())
	}
	return nil
}

// strictControlOff 关掉：删解析锁（只删我们写的）→ 删标记和选择文件 → 已回国时清掉回国拦截。返回说明（别人的文件没删等）。
func (d *Daemon) strictControlOff(ctx context.Context, why string) ([]string, error) {
	d.strictMu.Lock()
	defer d.strictMu.Unlock()
	var notes []string
	if lk := d.opts.Sys.ResolverLock; lk != nil {
		rr, err := lk.Remove()
		if err != nil {
			return nil, usererror.Wrap("关掉严格管控（删除 Claude 域名解析锁）", err, "开关仍是开。请重试。")
		}
		if len(rr.Left) > 0 {
			notes = append(notes, "解析锁里有别人写的或被改过的文件没有删："+strings.Join(rr.Left, "、"))
		}
	}
	for _, f := range []string{d.preparedMarker(), d.strictFile(state.ReturnBlockSetFile)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return notes, usererror.Wrap("关掉严格管控（删除开关）", err, "解析锁已删掉；请重试。")
		}
	}
	d.prepareSt.Store(&PrepareStatus{})
	d.checkResolverLock()
	if err := retryBusy(ctx, func() error { return d.m.DropReturnBlock(ctx) }); err != nil {
		notes = append(notes, "回国拦截没能马上清掉（"+err.Error()+"）：再执行一次关闭会重试，重启后也不会再加载")
	}
	d.events.Add("strict", "off", strings.Join(append([]string{why}, notes...), "；"))
	return notes, nil
}

// strictStartup 在启动时（首次准备之前）收拾开发构建留下的管控（发布构建才有这种情况）。返回是否收拾过：收拾过时
// Recover 之后还要清一次回国拦截（旧进程加载的那一组在 pf 里还在）。
func (d *Daemon) strictStartup() bool {
	if !d.strictDevLeftover() {
		return false
	}
	if _, err := d.strictControlOffFiles(); err != nil {
		d.events.Add("strict", "dev_leftover_failed", err.Error())
		return false
	}
	d.events.Add("strict", "off", StrictControlDevLeftoverNote)
	return true
}

// strictControlOffFiles 是关掉的文件部分（启动时用：状态机还没恢复，不碰 pf）。
func (d *Daemon) strictControlOffFiles() ([]string, error) {
	var notes []string
	if lk := d.opts.Sys.ResolverLock; lk != nil {
		rr, err := lk.Remove()
		if err != nil {
			return nil, err
		}
		notes = append(notes, rr.Left...)
	}
	for _, f := range []string{d.preparedMarker(), d.strictFile(state.ReturnBlockSetFile)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return notes, err
		}
	}
	return notes, nil
}

// retryBusy：监护的轮次会短暂占着状态机的忙标记，碰上时最多再等 3 秒。
func retryBusy(ctx context.Context, f func() error) error {
	var err error
	for i := 0; i < 30; i++ {
		if err = f(); !errors.Is(err, state.ErrBusy) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(100 * time.Millisecond):
		}
	}
	return err
}

func (d *Daemon) handleStrictGet(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	writeJSON(w, http.StatusOK, d.strictView())
}

func (d *Daemon) handleStrictPut(w http.ResponseWriter, r *http.Request) {
	var strict struct {
		Enabled *bool `json:"enabled"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&strict) != nil || strict.Enabled == nil || dec.More() {
		writeErr(w, http.StatusBadRequest, api.ErrorBody{Error: "请求体不合法：只认 {\"enabled\": true|false}", Field: "enabled"})
		return
	}
	if !d.strictAvailable() {
		writeErr(w, http.StatusNotImplemented, api.ErrorBody{Code: api.CodeUnsupported, Error: usererror.New("切换严格管控", "这次安装没有打开启动管控", "严格管控只在打开了启动管控的安装里有。", nil).Error()})
		return
	}
	if *strict.Enabled {
		if err := d.strictControlOn(r.Context()); err != nil {
			if errors.Is(err, ErrUninstalledOp) {
				writeErr(w, http.StatusConflict, api.ErrorBody{Code: api.CodeUninstalled, Error: UninstalledText})
				return
			}
			writeErr(w, http.StatusInternalServerError, api.ErrorBody{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, d.strictView())
		return
	}
	notes, err := d.strictControlOff(r.Context(), "用户关掉")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, api.ErrorBody{Error: err.Error()})
		return
	}
	v := d.strictView()
	v.Notes = append(v.Notes, notes...)
	writeJSON(w, http.StatusOK, v)
}

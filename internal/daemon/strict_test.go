package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-abroad/internal/pf"
	"claude-abroad/internal/state"
)

// v0.76 严格管控：打开了启动管控的安装默认关——不写解析锁、第三层不结束、回国不结束 Claude、回国后不加载回国拦截；
// 打开后是 v0.75 之前的行为（已回国时马上加载回国拦截）；关掉全部撤掉；发布构建收拾开发构建留下的“测试”管控。

func strictEnv(t *testing.T) *prepEnv {
	t.Helper()
	e := newPrepEnv(t)
	_ = os.Remove(filepath.Join(e.dir, state.ReturnBlockSetFile)) // 去掉 newPrepEnv 预置的“开”
	return e
}

func strictPut(t *testing.T, d *Daemon, on bool) StrictControlView {
	t.Helper()
	b, _ := json.Marshal(map[string]bool{"enabled": on})
	code, raw := call(t, d, "PUT", "/v1/settings/strict-control", b)
	var v StrictControlView
	if code != 200 || json.Unmarshal(raw, &v) != nil {
		t.Fatalf("PUT %v：%d %s", on, code, raw)
	}
	return v
}

func TestStrictControlDefaultOffThenOnOff(t *testing.T) {
	e := strictEnv(t)
	d := e.start(false)
	st := status(t, d)
	if st.StrictControl == nil || !st.StrictControl.Available || st.StrictControl.On {
		t.Fatalf("默认关：%+v", st.StrictControl)
	}
	if _, err := os.Stat(e.lock.Dir); err == nil {
		t.Fatal("默认关时不应写解析锁")
	}
	if d.prepareProblem() != "" {
		t.Fatal("默认关时首次准备不应挡住启用")
	}
	post(t, d, "/v1/enable", 200)
	kills := e.sys.Kill.Calls()
	cn := restoreWith(t, d, false)
	if cn.Preview.WillKill || cn.ReturnBlock {
		t.Fatalf("关着时回国预览应写不结束 Claude、不保留回国拦截：%+v", cn)
	}
	if e.sys.Kill.Calls() != kills {
		t.Fatal("关着时回国不应结束 Claude")
	}
	if e.sys.PF.Active(pf.DefaultAnchor) || len(e.sys.PF.Tokens()) != 0 {
		t.Fatalf("关着时回国后不应有回国拦截：%s", e.sys.PF.Raw(pf.DefaultAnchor))
	}
	if p := d.guardPolicyPeek(); !p.Allowed {
		t.Fatal("关着时第三层不应结束任何进程（已回国）")
	}

	// 打开（已回国）：写解析锁和标记，马上加载回国拦截，第三层不允许启动
	v := strictPut(t, d, true)
	if !v.On || !v.Done {
		t.Fatalf("打开：%+v", v)
	}
	if !e.lock.Check().Effective {
		t.Fatal("打开后解析锁应生效")
	}
	want, _ := pf.Render(pf.ReturnBlockConfig())
	if string(e.sys.PF.Raw(pf.DefaultAnchor)) != string(want) || !e.sys.PF.Active(pf.DefaultAnchor) {
		t.Fatalf("打开后应马上加载回国拦截：%s", e.sys.PF.Raw(pf.DefaultAnchor))
	}
	if p := d.guardPolicyPeek(); p.Allowed || !p.CoverAll {
		t.Fatalf("打开后已回国时应不允许启动：%+v", p)
	}
	if !status(t, d).ReturnBlock.Active {
		t.Fatal("状态里回国拦截应生效")
	}
	// 重启后仍是开
	d = e.restart(t, d, false)
	if st := status(t, d); !st.StrictControl.On || !st.ReturnBlock.Active {
		t.Fatalf("重启后：%+v %+v", st.StrictControl, st.ReturnBlock)
	}

	// 关掉：解析锁删掉、回国拦截清掉、第三层放开
	v = strictPut(t, d, false)
	if v.On {
		t.Fatalf("关掉：%+v", v)
	}
	if e.lock.Check().Written {
		t.Fatal("关掉后解析锁应删掉")
	}
	if e.sys.PF.Active(pf.DefaultAnchor) || len(e.sys.PF.Tokens()) != 0 {
		t.Fatalf("关掉后回国拦截应清掉：%s tokens=%v", e.sys.PF.Raw(pf.DefaultAnchor), e.sys.PF.Tokens())
	}
	if p := d.guardPolicyPeek(); !p.Allowed {
		t.Fatal("关掉后第三层应放开")
	}
	for _, f := range []string{PreparedFile, state.ReturnBlockSetFile} {
		if _, err := os.Lstat(filepath.Join(e.dir, f)); err == nil {
			t.Fatalf("关掉后 %s 应删掉", f)
		}
	}
	d = e.restart(t, d, false)
	if st := status(t, d); st.StrictControl.On || e.lock.Check().Written {
		t.Fatalf("关掉后重启应仍是关：%+v", st.StrictControl)
	}
}

// 请求体严格；没打开启动管控时 501。
func TestStrictControlAPI(t *testing.T) {
	e := strictEnv(t)
	d := e.start(false)
	for _, body := range []string{`{}`, `{"enabled":1}`, `{"enabled":true,"x":1}`, `nope`} {
		if code, raw := call(t, d, "PUT", "/v1/settings/strict-control", []byte(body)); code != 400 {
			t.Fatalf("%s：%d %s", body, code, raw)
		}
	}
	e2 := newEnv(t)
	d2 := e2.start(e2.opts())
	if code, raw := call(t, d2, "PUT", "/v1/settings/strict-control", []byte(`{"enabled":true}`)); code != 501 {
		t.Fatalf("没打开启动管控：%d %s", code, raw)
	}
	if st := status(t, d2); st.StrictControl != nil {
		t.Fatal("没打开启动管控时状态里不应有严格管控")
	}
	// 没打开启动管控的安装（M2–M5 的真机脚本）回国照旧结束 Claude
	if !d2.strictKillOK() {
		t.Fatal("没打开启动管控时回国照旧结束 Claude")
	}
}

// 发布构建（测试默认不带 abroaddev 标签）遇到开发构建留下的“测试”选择文件：启动时按关收拾——解析锁、标记、选择文件
// 都删掉，旧进程加载的回国拦截也清掉。
func TestStrictControlDevLeftover(t *testing.T) {
	if pf.DevBuild {
		t.Skip("只在发布构建里收拾")
	}
	e := newPrepEnv(t)
	d := e.start(true) // 开发安装：只管测试目标，严格管控开着、选择文件是“测试”
	post(t, d, "/v1/enable", 200)
	restoreWith(t, d, false)
	if !e.lock.Check().Written || !e.sys.PF.Active(pf.DefaultAnchor) {
		t.Fatal("前提：开发安装的解析锁和回国拦截都在")
	}
	if err := d.Shutdown(); err != nil {
		t.Fatal(err)
	}
	d = e.start(false) // 升级成发布构建
	st := status(t, d)
	if st.StrictControl.On || e.lock.Check().Written || e.sys.PF.Active(pf.DefaultAnchor) || len(e.sys.PF.Tokens()) != 0 {
		t.Fatalf("应收拾干净：%+v lock=%+v anchor=%s", st.StrictControl, e.lock.Check(), e.sys.PF.Raw(pf.DefaultAnchor))
	}
	found := false
	for _, ev := range st.Events {
		found = found || (ev.Source == "strict" && ev.Detail == StrictControlDevLeftoverNote)
	}
	if !found {
		t.Fatal("应记一条事件")
	}
}

// 打开的后果：命令行打印的和应用文字表里的逐字相同。
func TestStrictConsequencesInAppStrings(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "app", "Sources", "AbroadKit", "Strings.swift"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range StrictControlConsequences {
		if !strings.Contains(string(b), `"`+c+`"`) {
			t.Fatalf("应用的文字表里没有这一句：%s", c)
		}
	}
}

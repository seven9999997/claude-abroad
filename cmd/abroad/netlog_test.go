package main

import (
	"bytes"
	"strings"
	"testing"

	"claude-abroad/internal/apiclient"
)

// 后台服务比命令行旧：不认的接口回没有说明的 404，命令行要说清楚原因和下一步，不能打一个空行。
func TestEmptyErrorBodyExplained(t *testing.T) {
	for _, c := range []struct {
		code int
		want string
	}{
		{404, "版本比命令行旧"},
		{500, "HTTP 500"},
	} {
		var errb bytes.Buffer
		a := &app{stderr: &errb}
		if got := a.codeOf(apiclient.Response{Code: c.code}); got != ExitFail {
			t.Errorf("%d：退出码 %d，应为 %d", c.code, got, ExitFail)
		}
		if !strings.Contains(errb.String(), c.want) {
			t.Errorf("%d：提示是 %q，应含 %q", c.code, errb.String(), c.want)
		}
	}
}

func TestNetLogUsage(t *testing.T) {
	for _, args := range [][]string{{"0"}, {"241"}, {"abc"}, {"5", "6"}} {
		var errb bytes.Buffer
		a := &app{stderr: &errb}
		if got := cmdNetLogSet(true)(a, args); got != ExitUsage {
			t.Errorf("netlog on %v：退出码 %d，应为用法错误", args, got)
		}
	}
	var errb bytes.Buffer
	if got := cmdNetLogSet(false)(&app{stderr: &errb}, []string{"x"}); got != ExitUsage {
		t.Errorf("netlog off 带参数应为用法错误，得到 %d", got)
	}
	if got := cmdNetLog(&app{stderr: &errb}, []string{"--kind"}); got != ExitUsage {
		t.Errorf("--kind 缺值应为用法错误，得到 %d", got)
	}
}

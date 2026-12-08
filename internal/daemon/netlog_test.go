package daemon

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// v0.80 联网记录：默认关；打开后已启用状态下的连接按应用记下，Claude 的核对结论按“有没有直连”给；
// 诊断包不带；参数不合法回 400；关掉不清空、清空要显式。
func TestNetLogAPI(t *testing.T) {
	c := newM3DaemonCore(t, m3Rules, &m3Direct{pinnedSet: map[string]bool{}}, func(e *m3Env, _ *Options) {
		e.dp.SetIdent(cdIdent{})
	})
	get := func(path string, v any) {
		t.Helper()
		code, raw := call(t, c.d, "GET", path, nil)
		if code != 200 || json.Unmarshal(raw, v) != nil {
			t.Fatalf("GET %s：%d %s", path, code, raw)
		}
	}
	var v NetLogView
	get("/v1/netlog", &v)
	if v.Status.On || len(v.Records) != 0 || v.Note == "" {
		t.Fatalf("默认应当关着、没有记录：%+v", v)
	}
	var s NetLogSummaryView
	get("/v1/netlog/summary", &s)
	if s.Claude.OK || !strings.Contains(s.Claude.Verdict, "还没有") {
		t.Fatalf("没有记录时的结论不对：%+v", s.Claude)
	}

	if code, raw := call(t, c.d, "PUT", "/v1/netlog", []byte(`{"on":true,"minutes":999}`)); code != 400 {
		t.Fatalf("超过上限应 400：%d %s", code, raw)
	}
	if code, raw := call(t, c.d, "PUT", "/v1/netlog", []byte(`{"on":true}`)); code != 200 || !strings.Contains(string(raw), `"on":true`) {
		t.Fatalf("打开：%d %s", code, raw)
	}

	for i, x := range []struct {
		base uint16
		host string
	}{
		{24000, "api.anthropic.com"}, // Claude
		{22000, "direct.example.net"},
	} {
		dst := netip.AddrPortFrom(c.lookup(t, x.host), 443)
		if err := c.echo(t, x.base+uint16(i)+10, dst); err != nil {
			t.Fatalf("%s：%v", x.host, err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		get("/v1/netlog?kind=conn", &v)
		if len(v.Records) >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(v.Records) != 2 {
		t.Fatalf("应有两条连接记录：%+v", v.Records)
	}
	get("/v1/netlog?claude=1&kind=conn", &v)
	if len(v.Records) != 1 || v.Records[0].Domain != "api.anthropic.com" || !strings.HasPrefix(v.Records[0].Action, "proxy:") {
		t.Fatalf("Claude 的记录不对：%+v", v.Records)
	}
	get("/v1/netlog?kind=dns&domain=anthropic", &v)
	if len(v.Records) != 1 {
		t.Fatalf("应有 Claude 域名的 DNS 记录：%+v", v.Records)
	}
	get("/v1/netlog/summary", &s)
	if !s.Claude.OK || s.Claude.Proxied != 1 || s.Claude.Direct != 0 || len(s.Apps) != 2 || !s.Apps[0].Claude {
		t.Fatalf("汇总不对：%+v", s)
	}
	if len(s.DNS) != 2 {
		t.Fatalf("DNS 应按域名汇总成两行：%+v", s.DNS)
	}

	for _, bad := range []string{"/v1/netlog?kind=x", "/v1/netlog?since=-1", "/v1/netlog?limit=999999"} {
		if code, _ := call(t, c.d, "GET", bad, nil); code != 400 {
			t.Errorf("%s 应 400，得到 %d", bad, code)
		}
	}
	_, raw := call(t, c.d, "GET", "/v1/diagnostics", nil)
	if strings.Contains(string(raw), "direct.example.net") {
		t.Fatal("诊断包不应带联网记录")
	}
	if _, raw := call(t, c.d, "PUT", "/v1/netlog", []byte(`{"on":false}`)); !strings.Contains(string(raw), `"on":false`) || strings.Contains(string(raw), `"count":0`) {
		t.Fatalf("关掉不清空：%s", raw)
	}
	if _, raw := call(t, c.d, "DELETE", "/v1/netlog", nil); !strings.Contains(string(raw), `"count":0`) {
		t.Fatalf("清空：%s", raw)
	}
}

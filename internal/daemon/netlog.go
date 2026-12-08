package daemon

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"claude-abroad/internal/api"
	"claude-abroad/internal/netlog"
)

// 联网记录（v0.80，设计 11.1）：已启用时网络栈里的 DNS 应答和每条连接的判定，按应用记在内存里，
// 用来核对出国有没有按规则拦截、代理、直连。默认关，打开时带时限；不落盘、不进诊断包。

// NetLogNote 是给用户的说明（接口、命令行共用）。
const NetLogNote = "只在“已启用”时有记录：进了出国网卡的 DNS 查询和连接，以及各自的去向（proxy:<出口> 走代理、direct 直连、block 拦截）。" +
	"只在内存里，到时自动停，后台服务重启就没了；里面有你访问的域名，只给本机本人看，诊断包不带。" +
	"DNS 查询大多由系统的 mDNSResponder 代发，所以按应用看要看连接记录；没进出国网卡的流量（被 pf 直接挡住的）不在这里。"

// NetLogSetting 是 PUT /v1/netlog 的请求体。
type NetLogSetting struct {
	On      bool `json:"on"`
	Minutes int  `json:"minutes,omitempty"` // 记录多久（分钟，默认 30，最多 240）
}

// NetLogView 是 GET /v1/netlog 的应答。
type NetLogView struct {
	Status  netlog.Status   `json:"status"`
	Enabled bool            `json:"enabled"` // 现在是不是“已启用”（没启用时网络栈不接管，不会有新记录）
	Records []netlog.Record `json:"records"`
	Note    string          `json:"note"`
}

// ClaudeCheck 是 Claude 连接的核对结果：应当全部走代理并接通。
type ClaudeCheck struct {
	Conns   int    `json:"conns"`
	Proxied int    `json:"proxied"` // 走代理的
	Direct  int    `json:"direct"`  // 直连的（不应该有）
	Blocked int    `json:"blocked"` // 拦截或判定前就拒的
	Failed  int    `json:"failed"`  // 走代理但没接通的
	OK      bool   `json:"ok"`      // 有连接、没有直连
	Verdict string `json:"verdict"` // 一句话结论
}

// NetLogSummaryView 是 GET /v1/netlog/summary 的应答。
type NetLogSummaryView struct {
	Status  netlog.Status    `json:"status"`
	Enabled bool             `json:"enabled"`
	Claude  ClaudeCheck      `json:"claude"`
	Apps    []netlog.AppStat `json:"apps"`
	DNS     []netlog.DNSStat `json:"dns"` // DNS 查询按域名汇总（和连接分开）
	Note    string           `json:"note"`
}

func (d *Daemon) startNetLog() {
	if dp := d.opts.Sys.Data; dp != nil && dp.proxy != nil {
		dp.proxy.SetNetLog(d.netlog)
	}
}

func (d *Daemon) stopNetLog() {
	if dp := d.opts.Sys.Data; dp != nil && dp.proxy != nil {
		dp.proxy.SetNetLog(nil)
	}
}

func (d *Daemon) netLogEnabled() bool {
	dp := d.opts.Sys.Data
	return dp != nil && dp.Enabled()
}

// netLogFilter 读查询参数：app、domain（含这段文字）、app_is、target（正好是汇总里的应用、目标）、kind（dns、tcp、udp、conn）、claude=1、problem=1、since（ID）、limit（最多 5000）。
func netLogFilter(r *http.Request) (netlog.Filter, *api.ErrorBody) {
	q := r.URL.Query()
	f := netlog.Filter{App: q.Get("app"), Domain: q.Get("domain"), AppIs: q.Get("app_is"), Target: q.Get("target"), Kind: q.Get("kind"),
		Claude: q.Get("claude") == "1" || q.Get("claude") == "true", Problem: q.Get("problem") == "1" || q.Get("problem") == "true"}
	switch f.Kind {
	case "", "dns", "tcp", "udp", "conn":
	default:
		return f, &api.ErrorBody{Error: "kind 只认 dns、tcp、udp、conn", Field: "kind"}
	}
	if s := q.Get("since"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return f, &api.ErrorBody{Error: "since 要是记录的 ID（非负整数）", Field: "since"}
		}
		f.SinceID = n
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > netlog.Capacity {
			return f, &api.ErrorBody{Error: fmt.Sprintf("limit 要在 0 到 %d 之间", netlog.Capacity), Field: "limit"}
		}
		f.Limit = n
	}
	return f, nil
}

// handleNetLog 是 GET /v1/netlog。
func (d *Daemon) handleNetLog(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	f, bad := netLogFilter(r)
	if bad != nil {
		writeErr(w, http.StatusBadRequest, *bad)
		return
	}
	writeJSON(w, http.StatusOK, NetLogView{Status: d.netlog.Status(), Enabled: d.netLogEnabled(), Records: d.netlog.List(f), Note: NetLogNote})
}

// handleNetLogSummary 是 GET /v1/netlog/summary：按应用、按域名汇总连接，附 Claude 的核对结果。
func (d *Daemon) handleNetLogSummary(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	f, bad := netLogFilter(r)
	if bad != nil {
		writeErr(w, http.StatusBadRequest, *bad)
		return
	}
	apps := d.netlog.Summary(f)
	if apps == nil {
		apps = []netlog.AppStat{}
	}
	writeJSON(w, http.StatusOK, NetLogSummaryView{Status: d.netlog.Status(), Enabled: d.netLogEnabled(),
		Claude: claudeCheck(d.netlog.Summary(netlog.Filter{Claude: true})), Apps: apps, DNS: d.netlog.DNSSummary(f), Note: NetLogNote})
}

// claudeCheck 汇总 Claude 的连接：应当全部走代理（直连一条都不该有）。
func claudeCheck(apps []netlog.AppStat) ClaudeCheck {
	var c ClaudeCheck
	for _, a := range apps {
		c.Conns += a.Conns
		c.Failed += a.Failed
		for act, n := range a.Actions {
			switch {
			case strings.HasPrefix(act, "proxy:"):
				c.Proxied += n
			case act == "direct":
				c.Direct += n
			default:
				c.Blocked += n
			}
		}
	}
	c.OK = c.Conns > 0 && c.Direct == 0
	switch {
	case c.Conns == 0:
		c.Verdict = "还没有 Claude 的连接记录：先打开记录，再在“已启用”状态下用一下 Claude Code 或 Claude 桌面版。"
	case c.Direct > 0:
		c.Verdict = fmt.Sprintf("有 %d 条 Claude 的连接是直连的，没走代理：请看下面 direct 的域名和判定理由，检查分流规则。", c.Direct)
	case c.Failed > 0:
		c.Verdict = fmt.Sprintf("Claude 的连接都走了代理，没有直连；其中 %d 条没接通（出口或主代理的问题，不是泄漏）。", c.Failed)
	default:
		c.Verdict = "Claude 的连接全部走代理，没有直连。"
	}
	return c
}

// handleNetLogPut 是 PUT /v1/netlog：打开（带时限）或关掉。
func (d *Daemon) handleNetLogPut(w http.ResponseWriter, r *http.Request) {
	var req NetLogSetting
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if json.Unmarshal(b, &req) != nil {
		writeErr(w, http.StatusBadRequest, api.ErrorBody{Error: "请求体不合法：只认 {\"on\": true|false, \"minutes\": 分钟数}", Field: "on"})
		return
	}
	if req.Minutes < 0 || req.Minutes > netlog.MaxMinutes {
		writeErr(w, http.StatusBadRequest, api.ErrorBody{Error: fmt.Sprintf("minutes 要在 1 到 %d 之间（不填是 %d）", netlog.MaxMinutes, netlog.DefaultMinutes), Field: "minutes"})
		return
	}
	var st netlog.Status
	if req.On {
		st = d.netlog.Start(req.Minutes)
		d.events.Add("netlog", "on", "")
	} else {
		st = d.netlog.Stop()
		d.events.Add("netlog", "off", "")
	}
	writeJSON(w, http.StatusOK, NetLogView{Status: st, Enabled: d.netLogEnabled(), Records: []netlog.Record{}, Note: NetLogNote})
}

// handleNetLogClear 是 DELETE /v1/netlog：清空（开关不变）。
func (d *Daemon) handleNetLogClear(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	st := d.netlog.Clear()
	writeJSON(w, http.StatusOK, NetLogView{Status: st, Enabled: d.netLogEnabled(), Records: []netlog.Record{}, Note: NetLogNote})
}

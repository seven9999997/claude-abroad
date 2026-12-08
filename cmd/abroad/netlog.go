package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 联网记录（v0.80）：abroad netlog ...

type netlogStatus struct {
	On      bool      `json:"on"`
	Since   time.Time `json:"since"`
	Until   time.Time `json:"until"`
	Count   int       `json:"count"`
	Dropped uint64    `json:"dropped"`
}

type netlogRecord struct {
	ID         uint64    `json:"id"`
	Time       time.Time `json:"time"`
	Kind       string    `json:"kind"`
	App        string    `json:"app"`
	Claude     bool      `json:"claude"`
	Domain     string    `json:"domain"`
	DomainFrom string    `json:"domain_from"`
	Dst        string    `json:"dst"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason"`
	Result     string    `json:"result"`
	Error      string    `json:"error"`
	QType      string    `json:"qtype"`
	RCode      string    `json:"rcode"`
	Answer     string    `json:"answer"`
}

type netlogView struct {
	Status  netlogStatus   `json:"status"`
	Enabled bool           `json:"enabled"`
	Records []netlogRecord `json:"records"`
	Note    string         `json:"note"`
}

type netlogSummary struct {
	Status  netlogStatus `json:"status"`
	Enabled bool         `json:"enabled"`
	Claude  struct {
		Conns, Proxied, Direct, Blocked, Failed int
		OK                                      bool
		Verdict                                 string
	} `json:"claude"`
	Apps []struct {
		App     string         `json:"app"`
		Claude  bool           `json:"claude"`
		Conns   int            `json:"conns"`
		Actions map[string]int `json:"actions"`
		Failed  int            `json:"failed"`
		Domains []struct {
			Domain  string         `json:"domain"`
			Count   int            `json:"count"`
			Actions map[string]int `json:"actions"`
			Failed  int            `json:"failed"`
			Reasons []string       `json:"reasons"`
		} `json:"domains"`
	} `json:"apps"`
	Note string `json:"note"`
}

// netlogQuery 把过滤选项拼成查询参数。
func netlogQuery(f flagSet) (url.Values, error) {
	q := url.Values{}
	for _, k := range []string{"app", "domain", "kind", "limit"} {
		if v, ok := f.vals["--"+k]; ok {
			q.Set(k, v)
		}
	}
	if f.bools["--claude"] {
		q.Set("claude", "1")
	}
	if f.bools["--problem"] {
		q.Set("problem", "1")
	}
	if len(f.pos) > 0 {
		return q, fmt.Errorf("不认识的参数 %s", f.pos[0])
	}
	return q, nil
}

var netlogFilterFlags = []string{"--app", "--domain", "--kind", "--limit"}

// cmdNetLog 是 abroad netlog：看记录（--follow 每 2 秒追加新的，Ctrl-C 结束）。
func cmdNetLog(a *app, args []string) int {
	f, err := parseFlags(args, netlogFilterFlags, []string{"--claude", "--problem", "--follow"}, nil)
	if err != nil {
		return usageErr(a, err.Error())
	}
	q, err := netlogQuery(f)
	if err != nil {
		return usageErr(a, err.Error())
	}
	resp, code := a.call("GET", "/v1/netlog?"+q.Encode(), nil)
	if code != ExitOK {
		return code
	}
	if !f.bools["--follow"] {
		return a.out(resp, func() {
			var v netlogView
			_ = json.Unmarshal(resp.Body, &v)
			printNetLogHeader(a, v.Status, v.Enabled)
			if len(v.Records) == 0 {
				fmt.Fprintln(a.stdout, "（没有符合条件的记录）")
			}
			printNetLogRecords(a, v.Records)
		})
	}
	var v netlogView
	_ = json.Unmarshal(resp.Body, &v)
	if !a.json {
		printNetLogHeader(a, v.Status, v.Enabled)
		fmt.Fprintln(a.stdout, "持续显示新记录，Ctrl-C 结束")
	}
	last := uint64(0)
	emit := func(rs []netlogRecord) {
		for _, r := range rs {
			if a.json {
				b, _ := json.Marshal(r)
				fmt.Fprintln(a.stdout, string(b))
			} else {
				printNetLogRecords(a, []netlogRecord{r})
			}
			if r.ID > last {
				last = r.ID
			}
		}
	}
	emit(v.Records)
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return ExitOK
		case <-t.C:
		}
		q.Set("since", strconv.FormatUint(last, 10))
		resp, code := a.call("GET", "/v1/netlog?"+q.Encode(), nil)
		if code != ExitOK {
			return code
		}
		var nv netlogView
		_ = json.Unmarshal(resp.Body, &nv)
		emit(nv.Records)
	}
}

// cmdNetLogSet 是 abroad netlog on [分钟] | off。
func cmdNetLogSet(on bool) func(a *app, args []string) int {
	return func(a *app, args []string) int {
		body := map[string]any{"on": on}
		switch {
		case on && len(args) == 1:
			n, err := strconv.Atoi(strings.TrimSuffix(args[0], "m"))
			if err != nil || n < 1 || n > 240 {
				return usageErr(a, "记录时长是 1 到 240 之间的分钟数，如 abroad netlog on 60")
			}
			body["minutes"] = n
		case len(args) > 0:
			if on {
				return usageErr(a, "用法：abroad netlog on [分钟]")
			}
			return usageErr(a, "netlog off 不接受参数")
		}
		resp, code := a.call("PUT", "/v1/netlog", body)
		if code != ExitOK {
			return code
		}
		return a.out(resp, func() {
			var v netlogView
			_ = json.Unmarshal(resp.Body, &v)
			printNetLogHeader(a, v.Status, v.Enabled)
			if on {
				fmt.Fprintln(a.stdout, "现在去用一下要核对的应用，然后：abroad netlog claude（Claude 是否全部走代理）、abroad netlog apps（按应用汇总）、abroad netlog --follow（实时看）")
			}
		})
	}
}

// cmdNetLogClear 是 abroad netlog clear。
func cmdNetLogClear(a *app, args []string) int {
	if len(args) > 0 {
		return usageErr(a, "netlog clear 不接受参数")
	}
	resp, code := a.call("DELETE", "/v1/netlog", nil)
	if code != ExitOK {
		return code
	}
	return a.out(resp, func() { fmt.Fprintln(a.stdout, "已清空联网记录") })
}

// cmdNetLogApps 是 abroad netlog apps：按应用、按域名汇总；cmdNetLogClaude 只看 Claude，并给结论。
func cmdNetLogApps(claudeOnly bool) func(a *app, args []string) int {
	return func(a *app, args []string) int {
		f, err := parseFlags(args, []string{"--app", "--domain"}, []string{"--claude", "--problem"}, nil)
		if err != nil {
			return usageErr(a, err.Error())
		}
		if claudeOnly {
			f.bools["--claude"] = true
		}
		q, err := netlogQuery(f)
		if err != nil {
			return usageErr(a, err.Error())
		}
		resp, code := a.call("GET", "/v1/netlog/summary?"+q.Encode(), nil)
		if code != ExitOK {
			return code
		}
		return a.out(resp, func() {
			var v netlogSummary
			_ = json.Unmarshal(resp.Body, &v)
			printNetLogHeader(a, v.Status, v.Enabled)
			if claudeOnly {
				c := v.Claude
				mark := "✓"
				if !c.OK {
					mark = "!"
				}
				fmt.Fprintf(a.stdout, "%s %s\n  Claude 连接 %d 条：走代理 %d、直连 %d、拦截 %d、没接通 %d\n\n", mark, c.Verdict, c.Conns, c.Proxied, c.Direct, c.Blocked, c.Failed)
			}
			if len(v.Apps) == 0 {
				fmt.Fprintln(a.stdout, "（没有连接记录）")
			}
			for _, ap := range v.Apps {
				tag := ""
				if ap.Claude {
					tag = "  [Claude]"
				}
				fmt.Fprintf(a.stdout, "%s%s  —  %d 条：%s", ap.App, tag, ap.Conns, actionsText(ap.Actions))
				if ap.Failed > 0 {
					fmt.Fprintf(a.stdout, "，没接通 %d", ap.Failed)
				}
				fmt.Fprintln(a.stdout)
				for _, d := range ap.Domains {
					line := fmt.Sprintf("    %-44s %4d  %s", d.Domain, d.Count, actionsText(d.Actions))
					if d.Failed > 0 {
						line += fmt.Sprintf("，没接通 %d", d.Failed)
					}
					if len(d.Reasons) > 0 {
						line += "  （" + strings.Join(d.Reasons, "、") + "）"
					}
					fmt.Fprintln(a.stdout, line)
				}
			}
		})
	}
}

func actionsText(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, "、")
}

func printNetLogHeader(a *app, st netlogStatus, enabled bool) {
	switch {
	case st.On:
		fmt.Fprintf(a.stdout, "联网记录：记录中，到 %s 自动停（共 %d 条", st.Until.Local().Format("15:04"), st.Count)
	default:
		fmt.Fprintf(a.stdout, "联网记录：没在记录（共 %d 条；打开：abroad netlog on [分钟]", st.Count)
	}
	if st.Dropped > 0 {
		fmt.Fprintf(a.stdout, "，较早的 %d 条已被挤掉", st.Dropped)
	}
	fmt.Fprintln(a.stdout, "）")
	if !enabled {
		fmt.Fprintln(a.stdout, "注意：现在不是“已启用”状态，出国网卡没有接管，不会有新记录。")
	}
}

func printNetLogRecords(a *app, rs []netlogRecord) {
	for _, r := range rs {
		app := r.App
		if app == "" {
			app = "-"
		}
		if r.Claude {
			app += " [Claude]"
		}
		ts := r.Time.Local().Format("15:04:05")
		if r.Kind == "dns" {
			ans := r.Answer
			if ans == "" {
				ans = "-"
			}
			fmt.Fprintf(a.stdout, "%s  dns  %-5s %-40s %-9s %-6s  %s\n", ts, r.QType, r.Domain, r.RCode, ans, app)
			continue
		}
		target := r.Domain
		if target == "" {
			target = r.Dst
		} else if strings.HasPrefix(r.Dst, ":") {
			target += r.Dst
		} else {
			target += " (" + r.Dst + ")"
		}
		act := r.Action
		if act == "" {
			act = "rejected"
		}
		extra := r.Reason
		if r.Result != "" && r.Result != "ok" {
			extra += "，" + r.Result
		}
		if r.Error != "" {
			extra += "：" + r.Error
		}
		fmt.Fprintf(a.stdout, "%s  %-4s %-48s → %-12s %s  （%s）\n", ts, r.Kind, target, act, app, strings.TrimPrefix(extra, "，"))
	}
}

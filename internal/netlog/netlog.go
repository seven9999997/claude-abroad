// Package netlog 是“联网记录”（设计 11.1 的 v0.80 段）：已启用时网络栈里每一次 DNS 应答和每一条连接的判定，
// 按应用记下来，用来核对“出国”有没有按规则把流量送进主代理、直连或拦截。
//
// 只在内存里（环形缓冲，不落盘、不进诊断包、不打日志）；默认关，打开时带时限，到时自动关；关掉不清空，
// 清空要显式调用。记录里有域名和目的地址（不含出口 IP、订阅地址、账号），所以接口只给本机本人看。
package netlog

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// 容量和时限。
const (
	// Capacity 是环形缓冲的条数上限（满了丢最旧的）。
	Capacity = 5000
	// DefaultMinutes 是不指定时长时记录多久。
	DefaultMinutes = 30
	// MaxMinutes 是一次最多记录多久。
	MaxMinutes = 240
)

// 记录的种类。
const (
	KindDNS = "dns"
	KindTCP = "tcp"
	KindUDP = "udp"
)

// 连接的结果。
const (
	ResultOK       = "ok"       // 接通（走代理：数据流已开；直连：拨号成功）
	ResultFailed   = "failed"   // 按判定去做了但没接通（出口不通、直连拨号失败等）
	ResultBlocked  = "blocked"  // 判定为拦截
	ResultRejected = "rejected" // 判定之前就拒了（闸门关、假地址没有映射、保留地址等）
)

// Record 是一条记录。DNS 记录用 Query*、Answer 字段；连接记录用 Action 等字段。
type Record struct {
	ID     uint64    `json:"id"`
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`             // dns、tcp、udp
	App    string    `json:"app"`              // 应用 ID（识别不到是 unknown；判定前就拒的为空）
	Claude bool      `json:"claude,omitempty"` // 识别为 Claude（桌面版、Claude Code 及其子进程）
	Domain string    `json:"domain,omitempty"` // 域名：DNS 的问题；连接的假地址映射、首包里的名字或反查
	// DomainFrom 是连接的域名从哪来：fake（假地址映射）、sniff（首包）、reverse（反查表）；空表示只有 IP。
	DomainFrom string `json:"domain_from,omitempty"`
	Dst        string `json:"dst,omitempty"` // 目的：假地址时只写端口（:443），真实 IP 时写 IP:端口

	// 连接
	Action string `json:"action,omitempty"` // proxy:<出口>、direct、block；判定前就拒的为空
	Reason string `json:"reason,omitempty"` // 判定理由或拒绝原因（rules.Reason 或 gate_closed、no_mapping、bad_dst）
	Result string `json:"result,omitempty"` // ok、failed、blocked、rejected
	Error  string `json:"error,omitempty"`  // 失败的类别（不含地址）

	// DNS
	QType  string `json:"qtype,omitempty"`  // A、AAAA、HTTPS ...
	RCode  string `json:"rcode,omitempty"`  // NOERROR、SERVFAIL ...
	Answer string `json:"answer,omitempty"` // fake（分配了假地址）、real（真实地址，名单内的域名）、empty（空应答）
}

// Filter 是查询条件（零值不过滤）。
type Filter struct {
	App     string // 应用 ID 里含这段文字（不分大小写）
	Domain  string // 域名里含这段文字（不分大小写）
	AppIs   string // 应用正好是它（汇总里的应用名，未识别的用 UnknownApp）；展开汇总的一行时用
	Target  string // 目标正好是它（汇总里的域名，没有域名时是目的 IP:端口）；展开汇总的一行时用
	Kind    string // dns、tcp、udp；"conn" 表示 tcp 和 udp
	Claude  bool   // 只看 Claude
	Problem bool   // 只看值得注意的：直连、失败、拦截、拒绝、DNS 非 NOERROR
	SinceID uint64 // 只要 ID 大于它的（跟踪新记录用）
	Limit   int    // 最多返回多少条（最新的那些）；0 表示 200
}

// Log 是联网记录。零值不可用，用 New。
type Log struct {
	mu    sync.Mutex
	now   func() time.Time
	buf   []Record
	next  int // 下一条写的位置
	full  bool
	id    uint64
	until time.Time // 记录到什么时候；零值表示没开
	since time.Time // 这一次打开的时刻
	drops uint64    // 缓冲满了被挤掉的条数
}

// New 返回空的记录。now 为 nil 时用 time.Now。
func New(now func() time.Time) *Log {
	if now == nil {
		now = time.Now
	}
	return &Log{now: now, buf: make([]Record, Capacity)}
}

// Status 是开关的状态。
type Status struct {
	On      bool      `json:"on"`
	Since   time.Time `json:"since,omitempty"`
	Until   time.Time `json:"until,omitempty"`
	Count   int       `json:"count"`   // 缓冲里的条数
	Dropped uint64    `json:"dropped"` // 缓冲满了被挤掉的条数
}

// Start 打开记录 minutes 分钟（<=0 用默认值，超过上限按上限）；已经开着时从现在起重新计时。
func (l *Log) Start(minutes int) Status {
	if minutes <= 0 {
		minutes = DefaultMinutes
	}
	if minutes > MaxMinutes {
		minutes = MaxMinutes
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !l.onLocked(now) {
		l.since = now
	}
	l.until = now.Add(time.Duration(minutes) * time.Minute)
	return l.statusLocked(now)
}

// Stop 关掉记录（不清空）。
func (l *Log) Stop() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.until = time.Time{}
	return l.statusLocked(l.now())
}

// Clear 清空缓冲（开关不变）。
func (l *Log) Clear() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = make([]Record, Capacity)
	l.next, l.full, l.drops = 0, false, 0
	return l.statusLocked(l.now())
}

// On 报告现在是否在记录（到时自动变成 false）。网络栈在热路径上调用，只取一次锁。
func (l *Log) On() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.onLocked(l.now())
}

func (l *Log) onLocked(now time.Time) bool { return !l.until.IsZero() && now.Before(l.until) }

// Status 返回开关的状态。
func (l *Log) Status() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.statusLocked(l.now())
}

func (l *Log) statusLocked(now time.Time) Status {
	s := Status{On: l.onLocked(now), Count: l.countLocked(), Dropped: l.drops}
	if !l.until.IsZero() {
		s.Since, s.Until = l.since, l.until
	}
	return s
}

func (l *Log) countLocked() int {
	if l.full {
		return len(l.buf)
	}
	return l.next
}

// Add 追加一条记录（没在记录时什么都不做），返回它的 ID（没记时是 0）。Time 为零时填现在。
func (l *Log) Add(r Record) uint64 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !l.onLocked(now) {
		return 0
	}
	if r.Time.IsZero() {
		r.Time = now
	}
	l.id++
	r.ID = l.id
	if l.full {
		l.drops++
	}
	l.buf[l.next] = r
	l.next++
	if l.next == len(l.buf) {
		l.next, l.full = 0, true
	}
	return r.ID
}

// SetApp 补上一条记录的应用（DNS 记录先记下、应用在后台识别完再补；记录已被挤掉时什么都不做）。
func (l *Log) SetApp(id uint64, app string, claude bool) {
	if l == nil || id == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.countLocked()
	if n == 0 || id > l.id || l.id-id >= uint64(n) {
		return
	}
	i := (l.next - 1 - int(l.id-id) + len(l.buf)) % len(l.buf)
	if l.buf[i].ID == id {
		l.buf[i].App, l.buf[i].Claude = app, claude
	}
}

// all 返回缓冲里的全部记录，从旧到新（拷贝）。
func (l *Log) all() []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.countLocked()
	out := make([]Record, 0, n)
	if l.full {
		out = append(out, l.buf[l.next:]...)
	}
	return append(out, l.buf[:l.next]...)
}

// Problem 报告这条记录值不值得注意：直连、没接通、拦截、拒绝，DNS 不是 NOERROR。
func (r Record) Problem() bool {
	if r.Kind == KindDNS {
		return r.RCode != "" && r.RCode != "NOERROR"
	}
	return r.Action == "direct" || r.Result != ResultOK
}

func (f Filter) match(r Record) bool {
	if r.ID <= f.SinceID {
		return false
	}
	switch f.Kind {
	case "":
	case "conn":
		if r.Kind == KindDNS {
			return false
		}
	default:
		if r.Kind != f.Kind {
			return false
		}
	}
	if f.Claude && !r.Claude {
		return false
	}
	if f.Problem && !r.Problem() {
		return false
	}
	if f.App != "" && !strings.Contains(strings.ToLower(r.App), strings.ToLower(f.App)) {
		return false
	}
	if f.Domain != "" && !strings.Contains(strings.ToLower(r.Domain), strings.ToLower(f.Domain)) {
		return false
	}
	if f.AppIs != "" && appKey(r) != f.AppIs {
		return false
	}
	if f.Target != "" && targetKey(r) != f.Target {
		return false
	}
	return true
}

// UnknownApp 是汇总里没识别出应用的那一组的名字。
const UnknownApp = "（判定前就拒了，未识别）"

// appKey 是汇总分组用的应用名。
func appKey(r Record) string {
	if r.App == "" {
		return UnknownApp
	}
	return r.App
}

// targetKey 是汇总分组用的目标：域名，没有域名时是目的 IP:端口。
func targetKey(r Record) string {
	if r.Domain == "" {
		return r.Dst
	}
	return r.Domain
}

// List 返回符合条件的记录，从旧到新，最多 Limit 条（取最新的）。
func (l *Log) List(f Filter) []Record {
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	out := []Record{}
	for _, r := range l.all() {
		if f.match(r) {
			out = append(out, r)
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// DomainStat 是一个应用访问一个域名的汇总。
type DomainStat struct {
	Domain  string         `json:"domain"`            // 没有域名时是目的 IP:端口
	Count   int            `json:"count"`             // 连接数
	Actions map[string]int `json:"actions"`           // 各去向的连接数（proxy:main、direct、block、rejected）
	Failed  int            `json:"failed,omitempty"`  // 没接通的
	Last    time.Time      `json:"last"`              // 最近一次
	Reasons []string       `json:"reasons,omitempty"` // 出现过的判定理由
}

// AppStat 是一个应用的汇总。
type AppStat struct {
	App     string         `json:"app"`
	Claude  bool           `json:"claude,omitempty"`
	Conns   int            `json:"conns"`
	Actions map[string]int `json:"actions"`
	Failed  int            `json:"failed,omitempty"`
	Domains []DomainStat   `json:"domains"`
}

// Summary 按应用汇总连接记录（不含 DNS），每个应用里按域名汇总。f 的 Kind 被忽略。
func (l *Log) Summary(f Filter) []AppStat {
	f.Kind, f.Limit = "conn", 0
	type key struct{ app, dom string }
	apps := map[string]*AppStat{}
	doms := map[key]*DomainStat{}
	reasons := map[key]map[string]bool{}
	for _, r := range l.all() {
		if !f.match(r) {
			continue
		}
		name := appKey(r)
		a := apps[name]
		if a == nil {
			a = &AppStat{App: name, Actions: map[string]int{}}
			apps[name] = a
		}
		a.Claude = a.Claude || r.Claude
		act := r.Action
		if act == "" {
			act = ResultRejected
		}
		a.Conns++
		a.Actions[act]++
		failed := r.Result == ResultFailed
		if failed {
			a.Failed++
		}
		d := targetKey(r)
		k := key{name, d}
		ds := doms[k]
		if ds == nil {
			ds = &DomainStat{Domain: d, Actions: map[string]int{}}
			doms[k] = ds
			reasons[k] = map[string]bool{}
		}
		ds.Count++
		ds.Actions[act]++
		if failed {
			ds.Failed++
		}
		if r.Time.After(ds.Last) {
			ds.Last = r.Time
		}
		if r.Reason != "" {
			reasons[k][r.Reason] = true
		}
	}
	for k, ds := range doms {
		for rs := range reasons[k] {
			ds.Reasons = append(ds.Reasons, rs)
		}
		sort.Strings(ds.Reasons)
		apps[k.app].Domains = append(apps[k.app].Domains, *ds)
	}
	out := make([]AppStat, 0, len(apps))
	for _, a := range apps {
		sort.Slice(a.Domains, func(i, j int) bool {
			if a.Domains[i].Count != a.Domains[j].Count {
				return a.Domains[i].Count > a.Domains[j].Count
			}
			return a.Domains[i].Domain < a.Domains[j].Domain
		})
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Claude != out[j].Claude {
			return out[i].Claude // Claude 排前面
		}
		if out[i].Conns != out[j].Conns {
			return out[i].Conns > out[j].Conns
		}
		return out[i].App < out[j].App
	})
	return out
}

// DNSStat 是一个域名的 DNS 查询汇总。
type DNSStat struct {
	Domain  string         `json:"domain"`
	Count   int            `json:"count"`
	Types   map[string]int `json:"types"`   // 查询类型 → 次数（A、AAAA、HTTPS ...）
	RCodes  map[string]int `json:"rcodes"`  // 应答码 → 次数（NOERROR、SERVFAIL ...）
	Answers map[string]int `json:"answers"` // 应答 → 次数（fake、real、empty）
	Last    time.Time      `json:"last"`
}

// DNSSummary 按域名汇总 DNS 查询（不含连接），次数多的在前。f 的 Kind 被忽略。
func (l *Log) DNSSummary(f Filter) []DNSStat {
	f.Kind, f.Limit = KindDNS, 0
	by := map[string]*DNSStat{}
	for _, r := range l.all() {
		if !f.match(r) {
			continue
		}
		s := by[r.Domain]
		if s == nil {
			s = &DNSStat{Domain: r.Domain, Types: map[string]int{}, RCodes: map[string]int{}, Answers: map[string]int{}}
			by[r.Domain] = s
		}
		s.Count++
		if r.QType != "" {
			s.Types[r.QType]++
		}
		if r.RCode != "" {
			s.RCodes[r.RCode]++
		}
		if r.Answer != "" {
			s.Answers[r.Answer]++
		}
		if r.Time.After(s.Last) {
			s.Last = r.Time
		}
	}
	out := make([]DNSStat, 0, len(by))
	for _, s := range by {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Domain < out[j].Domain
	})
	return out
}

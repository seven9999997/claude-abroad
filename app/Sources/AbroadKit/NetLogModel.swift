// 联网记录（设计 v0.80）的两个页面：“联网记录”（开关、筛选、记录列表、按应用汇总）和“Claude 域名”
// （Claude 是否全部走代理、本次记录里 Claude 访问过的全部域名、一直保存的不在内置名单之下的域名）。
// 记录只在后台服务的内存里；这里只读和开关，不保存任何东西。
import AbroadAPI
import Foundation

// MARK: - 接口

public extension APIClient {
    func netlog(_ query: String) async -> Outcome<DaemonNetLogView> { await get("/v1/netlog" + query) }
    func netlogSummary(_ query: String) async -> Outcome<DaemonNetLogSummaryView> { await get("/v1/netlog/summary" + query) }
    func putNetlog(on: Bool, minutes: Int? = nil) async -> Outcome<DaemonNetLogView> {
        struct B: Encodable { var on: Bool; var minutes: Int? }
        return await call(json("PUT", "/v1/netlog", B(on: on, minutes: on ? minutes : nil)))
    }
    func clearNetlog() async -> Outcome<DaemonNetLogView> { await call(HTTPRequest(method: "DELETE", path: "/v1/netlog")) }
}

/// 记录和汇总的显示规则（两个页面共用；纯函数，单测覆盖）。
public enum NetLogDisplay {
    /// 一条记录的状态色：走代理并接通是放行色；直连是“留意”；拦截、拒绝、没接通、DNS 出错是红色。
    public static func tone(_ r: NetlogRecord) -> StatusTone {
        if r.kind == "dns" { return r.rcode == nil || r.rcode == "NOERROR" ? .local : .blocked }
        if r.action == "direct" { return .attention }
        if r.result == "ok", r.action?.hasPrefix("proxy:") == true { return .pass }
        return .blocked
    }

    /// 去向的文字：proxy:main → 主代理；proxy:<出口> → 出口名；direct → 直连；block → 拦截；判定前就拒 → 被拒。
    public static func actionText(_ action: String?) -> String {
        guard let a = action, !a.isEmpty, a != "rejected" else { return L10n.nlActionRejected }
        if a == "proxy:main" { return L10n.nlActionMain }
        if a.hasPrefix("proxy:") { return L10n.nlActionExit(String(a.dropFirst("proxy:".count))) }
        switch a {
        case "direct": return L10n.nlActionDirect
        case "block": return L10n.nlActionBlock
        default: return a
        }
    }

    public static func actionTone(_ action: String) -> StatusTone {
        if action.hasPrefix("proxy:") { return .pass }
        if action == "direct" { return .attention }
        return .blocked
    }

    /// 一条记录的标题（域名，没有时是目的地址）和说明（协议、目的、判定理由、结果）。
    public static func target(_ r: NetlogRecord) -> String {
        if let d = r.domain, !d.isEmpty { return d }
        return r.dst ?? ""
    }

    public static func detail(_ r: NetlogRecord) -> String {
        if r.kind == "dns" {
            return [L10n.nlDNS, r.qtype, r.rcode, r.answer.map { L10n.nlAnswer($0) }].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
        }
        var parts = [r.kind.uppercased()]
        if let d = r.dst, !d.isEmpty { parts.append(d) }
        if let s = r.reason, !s.isEmpty { parts.append(L10n.nlReason(s)) }
        if let res = r.result, res == "failed" { parts.append(r.error ?? L10n.nlFailed) }
        return parts.joined(separator: " · ")
    }

    /// DNS 一个域名的说明：查询类型和应答（假地址、真实地址、空）各几次。
    public static func dnsLine(_ d: NetlogDNSStat) -> String {
        let types = (d.types ?? [:]).sorted { $0.key < $1.key }.map { "\($0.key) \($0.value)" }
        let answers = (d.answers ?? [:]).sorted { $0.key < $1.key }.map { "\(L10n.nlAnswer($0.key)) \($0.value)" }
        return (types + answers).joined(separator: " · ")
    }

    /// 应用的显示名：.app 包取包名，可执行文件取文件名，空的是“判定前就拒了”。
    public static func appName(_ app: String) -> String {
        if app.isEmpty { return L10n.nlAppUnknownRejected }
        if app == "unknown" { return L10n.nlAppUnknown }
        let last = app.split(separator: "/").last.map(String.init) ?? app
        return last.hasSuffix(".app") ? String(last.dropLast(4)) : last
    }

    /// 后台给的时间（RFC 3339，可能带小数秒）显示成本地的时:分:秒。
    public static func clock(_ s: String) -> String {
        guard let d = date(s) else { return s }
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        return f.string(from: d)
    }

    public static func date(_ s: String) -> Date? {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = f.date(from: s) { return d }
        f.formatOptions = [.withInternetDateTime]
        return f.date(from: s)
    }

    /// 开关状态的一句话。
    public static func statusLine(_ st: NetlogStatus, enabled: Bool) -> String {
        var s = st.on ? L10n.nlRecordingUntil(st.until.flatMap { date($0) }.map { hm($0) } ?? "") : L10n.nlNotRecording
        if st.dropped > 0 { s += L10n.nlDropped(st.dropped) }
        if !enabled { s += L10n.nlNotEnabled }
        return s
    }

    static func hm(_ d: Date) -> String {
        let f = DateFormatter()
        f.dateFormat = "HH:mm"
        return f.string(from: d)
    }
}

// MARK: - 联网记录页

@MainActor
public final class NetLogModel: PageModel {
    public enum Mode: String, CaseIterable, Sendable { case records, apps }
    /// 看什么：访问（连接）和 DNS 分开看（用户 2026-12-07）。
    public enum Kind: String, CaseIterable, Sendable { case conn, dns }

    @Published public private(set) var view: DaemonNetLogView?
    @Published public private(set) var summary: DaemonNetLogSummaryView?
    /// 默认按应用 → 域名或 IP → 逐条连接分层看（用户 2026-12-07）。
    @Published public var mode: Mode = .apps
    @Published public var kind: Kind = .conn {
        didSet { if kind != oldValue { targets = NetLogTargets() } } // 展开的是另一种的行
    }
    @Published public var appFilter = ""
    @Published public var domainFilter = ""
    @Published public var problemsOnly = false
    @Published public var claudeOnly = false
    /// 按应用汇总里展开了哪些应用（默认都收起，只看应用这一行）。
    @Published public var expandedApps: Set<String> = []
    /// 打开时记录多久（分钟）。
    @Published public var minutes = 30
    public static let minuteChoices = [10, 30, 60, 120, 240]
    /// 列表最多显示多少条（最新的）。
    public static let listLimit = 500

    /// 查询参数（筛选条件）。
    public func query(summary: Bool = false) -> String {
        var items = filterItems()
        if !summary {
            items.append(URLQueryItem(name: "kind", value: kind.rawValue))
            items.append(URLQueryItem(name: "limit", value: String(Self.listLimit)))
        }
        return NetLogTargets.encode(items)
    }

    /// 筛选框和勾选项对应的查询参数（逐条、汇总、展开一行都用）。
    func filterItems() -> [URLQueryItem] {
        var items: [URLQueryItem] = []
        let app = appFilter.trimmingCharacters(in: .whitespaces)
        let dom = domainFilter.trimmingCharacters(in: .whitespaces)
        if !app.isEmpty { items.append(URLQueryItem(name: "app", value: app)) }
        if !dom.isEmpty { items.append(URLQueryItem(name: "domain", value: dom)) }
        if claudeOnly, kind == .conn { items.append(URLQueryItem(name: "claude", value: "1")) } // DNS 不分 Claude
        if problemsOnly { items.append(URLQueryItem(name: "problem", value: "1")) }
        return items
    }

    /// 记录从新到旧（后台给的是从旧到新）。
    public var records: [NetlogRecord] { (view?.records ?? []).reversed() }
    public var apps: [NetlogAppStat] { summary?.apps ?? [] }
    /// DNS 查询按域名汇总（次数多的在前）。
    public var dnsDomains: [NetlogDNSStat] { summary?.dns ?? [] }

    public func toggleApp(_ app: String) {
        if expandedApps.contains(app) { expandedApps.remove(app) } else { expandedApps.insert(app) }
    }

    /// 是否已经全部展开（列表为空时算没有）。
    public var allAppsExpanded: Bool { !apps.isEmpty && apps.allSatisfy { expandedApps.contains($0.app) } }

    /// 全部展开或全部收起。
    public func toggleAllApps() {
        expandedApps = allAppsExpanded ? [] : Set(apps.map(\.app))
    }

    /// 汇总里展开了的域名（应用 + 目标），和它们的逐条连接。
    @Published public private(set) var targets = NetLogTargets()

    /// 展开或收起应用下的一个域名；展开时取回它的逐条连接（带上当前的筛选条件）。
    public func toggleTarget(app: String, target: String) async {
        let k = NetLogTargets.key(app: app, target: target)
        if targets.isOpen(k) { targets.close(k); return }
        targets.open(k)
        await loadTarget(app: app, target: target)
    }

    /// 展开或收起 DNS 的一个域名；展开时取回它的逐条查询。
    public func toggleDNS(_ domain: String) async {
        let k = NetLogTargets.key(app: nil, target: domain)
        if targets.isOpen(k) { targets.close(k); return }
        targets.open(k)
        await loadTarget(app: nil, target: domain)
    }

    private func loadTarget(app: String?, target: String) async {
        let q = NetLogTargets.query(filterItems(), app: app, target: target, kind: kind.rawValue)
        if case .ok(let v) = await client.netlog(q) { targets.set(NetLogTargets.key(app: app, target: target), v.records ?? []) }
    }

    private func reloadTargets() async {
        for k in targets.opened {
            let (app, target) = NetLogTargets.split(k)
            await loadTarget(app: app, target: target)
        }
    }
    public var status: NetlogStatus? { view?.status ?? summary?.status }
    public var enabled: Bool { view?.enabled ?? summary?.enabled ?? false }

    override public func load() async {
        let o = await client.netlog(query())
        if case .invalid(let t) = o, t.code == .notFound { // 后台服务是旧版本，不认这个接口
            state = .unsupported(ErrorText(raw: L10n.nlNeedsUpgrade))
            return
        }
        state = LoadState.from(o)
        guard case .ok(let v) = o else { return }
        view = v
        if case .ok(let s) = await client.netlogSummary(query(summary: true)) { summary = s }
        if mode == .apps { await reloadTargets() }
    }

    /// 自动刷新时用：失败不把页面换成错误页（下次再试）。
    public func refresh() async {
        guard state == .loaded else { return }
        if case .ok(let v) = await client.netlog(query()) { view = v }
        if mode == .apps, case .ok(let s) = await client.netlogSummary(query(summary: true)) { summary = s }
        if mode == .apps { await reloadTargets() }
    }

    public func setRecording(_ on: Bool) async {
        busy = true
        defer { busy = false }
        let o = await client.putNetlog(on: on, minutes: minutes)
        if await handle(o, op: nil) { await load() }
    }

    public func clear() async {
        busy = true
        defer { busy = false }
        let o = await client.clearNetlog()
        if await handle(o, op: nil) { await load() }
    }
}

// MARK: - Claude 域名页

@MainActor
public final class ClaudeTrafficModel: PageModel {
    /// 只看 Claude 的汇总（本次记录里）。
    @Published public private(set) var summary: DaemonNetLogSummaryView?
    /// 一直保存的、不在内置 Claude 域名之下的域名（M6-12）。
    @Published public private(set) var saved: DaemonClaudeDomainsView?
    @Published public var minutes = 30

    /// Claude 访问过的域名（把 Claude 的各个程序合在一起，按连接数排）。
    public var domains: [NetlogDomainStat] {
        var by: [String: NetlogDomainStat] = [:]
        for a in summary?.apps ?? [] {
            for d in a.domains ?? [] {
                guard var cur = by[d.domain] else { by[d.domain] = d; continue }
                cur.count += d.count
                cur.failed = (cur.failed ?? 0) + (d.failed ?? 0)
                var acts = cur.actions ?? [:]
                for (k, v) in d.actions ?? [:] { acts[k, default: 0] += v }
                cur.actions = acts
                cur.reasons = Array(Set((cur.reasons ?? []) + (d.reasons ?? []))).sorted()
                if d.last > cur.last { cur.last = d.last }
                by[d.domain] = cur
            }
        }
        return by.values.sorted { $0.count != $1.count ? $0.count > $1.count : $0.domain < $1.domain }
    }

    /// Claude 的程序（桌面版、Claude Code 等）各自的连接数。
    public var programs: [NetlogAppStat] { summary?.apps ?? [] }

    override public func load() async {
        let o = await client.netlogSummary("?claude=1")
        if case .invalid(let t) = o, t.code == .notFound {
            state = .unsupported(ErrorText(raw: L10n.nlNeedsUpgrade))
            return
        }
        state = LoadState.from(o)
        guard case .ok(let s) = o else { return }
        summary = s
        if case .ok(let cd) = await client.claudeDomains() { saved = cd }
    }

    public func refresh() async {
        guard state == .loaded else { return }
        if case .ok(let s) = await client.netlogSummary("?claude=1") { summary = s }
        await reloadTargets()
    }

    /// 展开了的域名（Claude 各程序合在一起）和它们的逐条连接。
    @Published public private(set) var targets = NetLogTargets()

    public func toggleTarget(_ target: String) async {
        let k = NetLogTargets.key(app: nil, target: target)
        if targets.isOpen(k) { targets.close(k); return }
        targets.open(k)
        await loadTarget(target)
    }

    private func loadTarget(_ target: String) async {
        let q = NetLogTargets.query([URLQueryItem(name: "claude", value: "1")], app: nil, target: target)
        if case .ok(let v) = await client.netlog(q) { targets.set(NetLogTargets.key(app: nil, target: target), v.records ?? []) }
    }

    private func reloadTargets() async {
        for k in targets.opened { await loadTarget(NetLogTargets.split(k).target) }
    }

    public func setRecording(_ on: Bool) async {
        busy = true
        defer { busy = false }
        let o = await client.putNetlog(on: on, minutes: minutes)
        if await handle(o, op: nil) { await load() }
    }

    public func clearSaved() async {
        if case .ok(let cd) = await client.clearClaudeDomains() { saved = cd }
    }
}

// MARK: - 汇总里展开一行

/// 汇总里展开了哪些域名、各自的逐条连接（默认都收起）。键是“应用 + 目标”，Claude 页不分应用。
public struct NetLogTargets: Sendable {
    /// 展开一行最多取多少条（最新的）。
    public static let limit = 200
    public private(set) var opened: [String] = []
    private var records: [String: [NetlogRecord]] = [:]

    public init() {}

    public static func key(app: String?, target: String) -> String { (app.map { $0 + "\n" } ?? "\n") + target }
    static func split(_ k: String) -> (app: String?, target: String) {
        guard let i = k.firstIndex(of: "\n") else { return (nil, k) }
        let app = String(k[..<i])
        return (app.isEmpty ? nil : app, String(k[k.index(after: i)...]))
    }

    public func isOpen(_ k: String) -> Bool { opened.contains(k) }
    /// 展开了的这一行的连接，从新到旧；还没取回时是 nil。
    public func list(_ k: String) -> [NetlogRecord]? { records[k] }

    mutating func open(_ k: String) { if !opened.contains(k) { opened.append(k) } }
    mutating func close(_ k: String) {
        opened.removeAll { $0 == k }
        records[k] = nil
    }
    mutating func set(_ k: String, _ rs: [NetlogRecord]) {
        guard opened.contains(k) else { return } // 取回之前已经收起了
        records[k] = rs.reversed()
    }

    /// 取一行的连接：筛选条件 + 正好这个应用（app_is）、正好这个目标（target），只要连接。
    static func query(_ base: [URLQueryItem], app: String?, target: String, kind: String = "conn") -> String {
        var items = base
        if let app { items.append(URLQueryItem(name: "app_is", value: app)) }
        items.append(URLQueryItem(name: "target", value: target))
        items.append(URLQueryItem(name: "kind", value: kind))
        items.append(URLQueryItem(name: "limit", value: String(limit)))
        return encode(items)
    }

    static func encode(_ items: [URLQueryItem]) -> String {
        var c = URLComponents()
        c.queryItems = items
        // URLComponents 不转义值里的“+”，后台会把它当成空格
        let q = (c.percentEncodedQuery ?? "").replacingOccurrences(of: "+", with: "%2B")
        return q.isEmpty ? "" : "?" + q
    }
}

// 联网记录、Claude 域名两个页面的视图模型（v0.80；假的传输层，不建窗口）。
import AbroadAPI
import Foundation
import Testing
@testable import AbroadKit

private let nlStatusOn = "{\"on\":true,\"since\":\"2026-12-07T10:00:00Z\",\"until\":\"2026-12-07T10:30:00Z\",\"count\":3,\"dropped\":0}"
private let nlRecords = """
[{"id":1,"time":"2026-12-07T10:00:01.123456+08:00","kind":"dns","app":"/usr/libexec/mDNSResponder","domain":"api.anthropic.com","qtype":"A","rcode":"NOERROR","answer":"fake"},
 {"id":2,"time":"2026-12-07T10:00:02Z","kind":"tcp","app":"/usr/local/bin/claude","claude":true,"domain":"api.anthropic.com","domain_from":"fake","dst":":443","action":"proxy:main","reason":"pinned","result":"ok"},
 {"id":3,"time":"2026-12-07T10:00:03Z","kind":"tcp","app":"/Applications/Safari.app","domain":"www.baidu.com","dst":":443","action":"direct","reason":"rule","result":"ok"}]
"""
private let nlApps = """
[{"app":"/usr/local/bin/claude","claude":true,"conns":3,"actions":{"proxy:main":3},"domains":[{"domain":"api.anthropic.com","count":2,"actions":{"proxy:main":2},"last":"2026-12-07T10:00:02Z","reasons":["pinned"]},{"domain":"statsig.anthropic.com","count":1,"actions":{"proxy:main":1},"last":"2026-12-07T10:00:01Z"}]},
 {"app":"/Applications/Claude.app","claude":true,"conns":1,"actions":{"proxy:main":1},"failed":1,"domains":[{"domain":"api.anthropic.com","count":1,"actions":{"proxy:main":1},"failed":1,"last":"2026-12-07T10:00:09Z","reasons":["claude_process"]}]}]
"""
private func nlView(_ records: String = nlRecords) -> String {
    "{\"status\":\(nlStatusOn),\"enabled\":true,\"records\":\(records),\"note\":\"只在内存里\"}"
}
private func nlSummary(direct: Int = 0) -> String {
    "{\"status\":\(nlStatusOn),\"enabled\":true,\"claude\":{\"conns\":4,\"proxied\":4,\"direct\":\(direct),\"blocked\":0,\"failed\":1,\"ok\":true,\"verdict\":\"Claude 的连接全部走代理\"},\"apps\":\(nlApps),\"note\":\"n\"}"
}

@MainActor
@Test func netlogLoadsAndBuildsQuery() async throws {
    let t = FakeTransport { req in
        if req.path.hasPrefix("/v1/netlog/summary") { return json(200, nlSummary()) }
        if req.path.hasPrefix("/v1/netlog") { return json(200, nlView()) }
        return json(404, "{}")
    }
    let m = NetLogModel(client: APIClient(transport: t))
    #expect(m.mode == .apps, "默认按应用、域名分组")
    await m.load()
    #expect(m.state == .loaded)
    #expect(m.records.map(\.id) == [3, 2, 1], "最新的在上面")
    #expect(m.apps.count == 2 && m.enabled && m.status?.on == true)
    #expect(t.requests.first?.path == "/v1/netlog?kind=conn&limit=500", "默认只看访问，DNS 分开")

    m.appFilter = " safari "
    m.domainFilter = "a b&c"
    m.kind = .conn
    m.problemsOnly = true
    m.claudeOnly = true
    let q = m.query()
    #expect(q == "?app=safari&domain=a%20b%26c&claude=1&problem=1&kind=conn&limit=500")
    #expect(m.query(summary: true) == "?app=safari&domain=a%20b%26c&claude=1&problem=1", "汇总不带 kind、limit")
}

@MainActor
@Test func netlogOldDaemonAsksForUpgrade() async {
    let t = FakeTransport { _ in HTTPResponse(status: 404, body: Data("404 page not found\n".utf8)) }
    let m = NetLogModel(client: APIClient(transport: t))
    await m.load()
    guard case .unsupported(let e) = m.state else { Issue.record("旧后台应提示升级，得到 \(m.state)"); return }
    #expect(e.raw == L10n.nlNeedsUpgrade)
    let c = ClaudeTrafficModel(client: APIClient(transport: t))
    await c.load()
    guard case .unsupported = c.state else { Issue.record("Claude 域名页也应提示升级，得到 \(c.state)"); return }
}

@MainActor
@Test func netlogStartStopClear() async throws {
    let t = FakeTransport { req in
        if req.path.hasPrefix("/v1/netlog/summary") { return json(200, nlSummary()) }
        return json(200, nlView())
    }
    let m = NetLogModel(client: APIClient(transport: t))
    m.minutes = 60
    await m.setRecording(true)
    await m.setRecording(false)
    await m.clear()
    let writes = t.requests.filter { $0.method != "GET" }
    #expect(writes.map(\.method) == ["PUT", "PUT", "DELETE"])
    let on = try JSONSerialization.jsonObject(with: writes[0].body ?? Data()) as? [String: Any]
    #expect(on?["on"] as? Bool == true && on?["minutes"] as? Int == 60)
    let off = try JSONSerialization.jsonObject(with: writes[1].body ?? Data()) as? [String: Any]
    #expect(off?["on"] as? Bool == false && off?["minutes"] == nil, "关的时候不带时长")
    #expect(m.state == .loaded && m.notice == nil)
}

@MainActor
@Test func netlogFailureShowsNotice() async {
    let t = FakeTransport { req in
        if req.method == "PUT" { return errBody(400, "invalid", "minutes 要在 1 到 240 之间") }
        return json(200, req.path.hasPrefix("/v1/netlog/summary") ? nlSummary() : nlView())
    }
    let m = NetLogModel(client: APIClient(transport: t))
    await m.load()
    await m.setRecording(true)
    #expect(m.notice?.kind == .error)
    #expect(m.state == .loaded, "操作失败不把页面换成错误页")
}

@MainActor
@Test func claudeTrafficMergesDomains() async {
    let t = FakeTransport { req in
        switch req.path {
        case "/v1/netlog/summary?claude=1": return json(200, nlSummary())
        case "/v1/claude-domains": return json(200, "{\"count\":1,\"domains\":[{\"domain\":\"www.example.org\",\"count\":2,\"first\":\"2026-12-01T00:00:00Z\",\"last\":\"2026-12-07T00:00:00Z\"}],\"note\":\"n\"}")
        default: return json(404, "{}")
        }
    }
    let m = ClaudeTrafficModel(client: APIClient(transport: t))
    await m.load()
    #expect(m.state == .loaded)
    #expect(m.programs.count == 2)
    let ds = m.domains
    #expect(ds.map(\.domain) == ["api.anthropic.com", "statsig.anthropic.com"], "两个 Claude 程序的同一域名合在一起，按次数排")
    #expect(ds[0].count == 3 && ds[0].failed == 1 && ds[0].actions?["proxy:main"] == 3)
    #expect(ds[0].reasons == ["claude_process", "pinned"] && ds[0].last == "2026-12-07T10:00:09Z")
    #expect(m.saved?.count == 1)
}

@Test func netlogDisplayRules() throws {
    let rs = try JSONDecoder().decode([NetlogRecord].self, from: Data(nlRecords.utf8))
    #expect(NetLogDisplay.tone(rs[0]) == .local)
    #expect(NetLogDisplay.tone(rs[1]) == .pass)
    #expect(NetLogDisplay.tone(rs[2]) == .attention, "直连要留意")
    var bad = rs[1]
    bad.result = "failed"
    #expect(NetLogDisplay.tone(bad) == .blocked)
    #expect(NetLogDisplay.actionText("proxy:main") == L10n.nlActionMain)
    #expect(NetLogDisplay.actionText("proxy:wg-a") == L10n.nlActionExit("wg-a"))
    #expect(NetLogDisplay.actionText(nil) == L10n.nlActionRejected)
    #expect(NetLogDisplay.appName("/Applications/Safari.app") == "Safari")
    #expect(NetLogDisplay.appName("/usr/local/bin/claude") == "claude")
    #expect(NetLogDisplay.appName("") == L10n.nlAppUnknownRejected)
    #expect(NetLogDisplay.date(rs[0].time) != nil && NetLogDisplay.date(rs[1].time) != nil, "带不带小数秒都认")
    #expect(NetLogDisplay.target(rs[1]) == "api.anthropic.com")
    #expect(NetLogDisplay.detail(rs[1]).contains(L10n.nlReason("pinned")))
    #expect(L10n.nlReason("gate_closed") != "gate_closed" && L10n.nlReason("whatever") == "whatever")
}

@MainActor
@Test func netlogAppsCollapse() async {
    let t = FakeTransport { req in
        if req.path.hasPrefix("/v1/netlog/summary") { return json(200, nlSummary()) }
        return json(200, nlView())
    }
    let m = NetLogModel(client: APIClient(transport: t))
    #expect(!m.allAppsExpanded, "没有应用时不算全部展开")
    m.mode = .apps
    await m.load()
    #expect(m.expandedApps.isEmpty, "默认都收起")
    m.toggleApp("/usr/local/bin/claude")
    #expect(m.expandedApps == ["/usr/local/bin/claude"] && !m.allAppsExpanded)
    m.toggleAllApps()
    #expect(m.allAppsExpanded)
    m.toggleAllApps()
    #expect(m.expandedApps.isEmpty)
    m.toggleApp("/usr/local/bin/claude")
    m.toggleApp("/usr/local/bin/claude")
    #expect(m.expandedApps.isEmpty)
}

@MainActor
@Test func netlogTargetExpands() async {
    let t = FakeTransport { req in
        if req.path.hasPrefix("/v1/netlog/summary") { return json(200, nlSummary()) }
        return json(200, nlView())
    }
    let m = NetLogModel(client: APIClient(transport: t))
    m.mode = .apps
    m.problemsOnly = true
    await m.load()
    let k = NetLogTargets.key(app: "/Apps/A+B.app", target: "1.2.3.4:443")
    #expect(!m.targets.isOpen(k) && m.targets.list(k) == nil, "默认收起")
    await m.toggleTarget(app: "/Apps/A+B.app", target: "1.2.3.4:443")
    #expect(m.targets.isOpen(k))
    #expect(m.targets.list(k)?.map(\.id) == [3, 2, 1], "从新到旧")
    #expect(t.requests.last?.path == "/v1/netlog?problem=1&app_is=/Apps/A%2BB.app&target=1.2.3.4:443&kind=conn&limit=200", "带上筛选、正好这个应用和目标")
    let n = t.requests.count
    await m.refresh()
    #expect(t.requests.count == n + 3, "刷新时连展开的一行一起取")
    await m.toggleTarget(app: "/Apps/A+B.app", target: "1.2.3.4:443")
    #expect(!m.targets.isOpen(k) && m.targets.list(k) == nil)

    let c = ClaudeTrafficModel(client: APIClient(transport: t))
    await c.load()
    await c.toggleTarget("api.anthropic.com")
    #expect(t.requests.last?.path == "/v1/netlog?claude=1&target=api.anthropic.com&kind=conn&limit=200")
    #expect(c.targets.list(NetLogTargets.key(app: nil, target: "api.anthropic.com"))?.count == 3)
}

@MainActor
@Test func netlogDNSSeparate() async {
    let dnsSummary = nlSummary().replacingOccurrences(of: "\"note\":\"n\"", with: "\"dns\":[{\"domain\":\"a.example\",\"count\":3,\"types\":{\"A\":2,\"AAAA\":1},\"rcodes\":{\"NOERROR\":3},\"answers\":{\"fake\":2},\"last\":\"2026-12-07T10:00:02Z\"}],\"note\":\"n\"")
    let t = FakeTransport { req in
        if req.path.hasPrefix("/v1/netlog/summary") { return json(200, dnsSummary) }
        return json(200, nlView())
    }
    let m = NetLogModel(client: APIClient(transport: t))
    m.claudeOnly = true
    await m.toggleTarget(app: "x", target: "y")
    #expect(m.targets.opened.count == 1)
    m.kind = .dns
    #expect(m.targets.opened.isEmpty, "换到 DNS 时收起访问里展开的行")
    #expect(m.query() == "?kind=dns&limit=500", "DNS 不带“只看 Claude”")
    await m.load()
    #expect(m.dnsDomains.map(\.domain) == ["a.example"])
    #expect(NetLogDisplay.dnsLine(m.dnsDomains[0]).contains("AAAA 1"))
    await m.toggleDNS("a.example")
    #expect(t.requests.last?.path == "/v1/netlog?target=a.example&kind=dns&limit=200")
    #expect(m.targets.list(NetLogTargets.key(app: nil, target: "a.example"))?.count == 3)
}

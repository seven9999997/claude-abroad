// v0.79a：节点列表的 UDP 两个补充取值（not_carried、untested）的文字和颜色；主代理页据以重新拉节点列表的 nodeRefreshKey。
import Testing
@testable import AbroadAPI
@testable import AbroadKit

@Test func nodeUDPExtraValues() {
    #expect(L10n.udpLabel("not_carried") == "UDP 会被拦截（节点不支持）")
    #expect(L10n.udpLabel("untested") == "UDP 待测（启用后自动测）")
    let labels = ["available", "unavailable", "not_carried", "untested", "unknown"].map { L10n.udpLabel($0) }
    #expect(Set(labels).count == labels.count, "每种取值的文字都不一样")
    var node = NodeRow(id: "n", name: "n", type: "vless", source: "s", udp: "not_carried")
    #expect(node.udpTone == .blocked)
    node.udp = "untested"
    #expect(node.udpTone == .checking)
    node.udp = "some_future_value"
    #expect(node.udpTone == .checking)
    #expect(node.udpLabel == L10n.udpLabel("unknown"), "不认识的取值按还不知道")
}

// 状态、当前节点的 UDP 实测结果、借用虚拟机开始和结束，都让 key 变（主代理页据此重新拉节点列表）；什么都没变时 key 不变。
@MainActor
@Test func nodeRefreshKeyFollowsStatus() async {
    let udp = Box("")
    let borrowing = Box("")
    let t = FakeTransport { req in
        if req.path == "/v1/status" {
            var s = String(statusJSON(state: "RESTORED", gate: false, reasons: ["state", "vm"]).dropLast())
            if !udp.v.isEmpty { s += ",\"main_udp\":\"\(udp.v)\"" }
            if !borrowing.v.isEmpty { s += ",\"borrow\":{\"op\":\"main_check\",\"step\":\"\(borrowing.v)\",\"since\":\"2026-11-27T00:00:00Z\"}" }
            return json(200, s + "}")
        }
        return json(404, "{\"error\":\"没有\",\"code\":\"not_found\"}")
    }
    let m = StatusModel(client: APIClient(transport: t), sleeper: NoSleep(), flow: ConfirmFlow(client: APIClient(transport: t)))
    _ = await m.refresh()
    let k0 = m.nodeRefreshKey
    _ = await m.refresh()
    #expect(m.nodeRefreshKey == k0, "没变化时不变")
    borrowing.v = "checking"
    _ = await m.refresh()
    let k1 = m.nodeRefreshKey
    #expect(k1 != k0, "开始借用虚拟机")
    borrowing.v = "pushing"
    _ = await m.refresh()
    #expect(m.nodeRefreshKey == k1, "借用中换步骤不算")
    borrowing.v = ""
    _ = await m.refresh()
    #expect(m.nodeRefreshKey == k0, "借用结束")
    udp.v = "unknown"
    _ = await m.refresh()
    let k2 = m.nodeRefreshKey
    #expect(k2 != k0)
    udp.v = "available"
    _ = await m.refresh()
    #expect(m.nodeRefreshKey != k2, "当前节点测出结果")
}

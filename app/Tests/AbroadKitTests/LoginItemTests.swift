// 开机时自动打开（2026-12-08）：第一次默认打开一次、用户关掉后不再自动打开、失败和要允许时的状态。
import Foundation
import Testing
@testable import AbroadKit

private struct Boom: LocalizedError { var errorDescription: String? { "被拒绝" } }

@MainActor
@Test func loginItemDefaultsOnOnce() {
    let svc = FakeLoginItem(state: .off)
    let flag = MemoryBool(false)
    let m = LoginItemModel(service: svc, defaulted: flag)
    m.applyDefault()
    #expect(m.isOn && svc.calls == [true] && flag.value, "第一次启动默认打开")
    m.set(false)
    #expect(!m.isOn)
    LoginItemModel(service: svc, defaulted: flag).applyDefault()
    #expect(svc.calls == [true, false], "用户关掉后，下次启动不再自动打开")
}

@MainActor
@Test func loginItemStates() {
    let unsupported = FakeLoginItem(state: .unsupported)
    let flag = MemoryBool(false)
    LoginItemModel(service: unsupported, defaulted: flag).applyDefault()
    #expect(unsupported.calls.isEmpty && flag.value == false, "不是打包的应用：不登记，也不算默认过")

    let pending = FakeLoginItem(state: .needsApproval)
    let p = LoginItemModel(service: pending, defaulted: MemoryBool(false))
    p.applyDefault()
    #expect(pending.calls.isEmpty && p.isOn, "已登记、等用户允许：不重复登记，开关显示为开")

    let svc = FakeLoginItem(state: .off)
    svc.failNext = Boom()
    let m = LoginItemModel(service: svc, defaulted: MemoryBool(true))
    m.set(true)
    #expect(!m.isOn && m.error?.contains("被拒绝") == true)
    m.set(true)
    #expect(m.isOn && m.error == nil, "成功后清掉错误")
}

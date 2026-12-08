// 菜单栏图标旁边的上海时间（2026-12-08）：文字、开关存取、整分钟刷新的等待时间。
import Foundation
import Testing
@testable import AbroadKit

@MainActor
@Test func menuBarClockText() {
    // 2026-12-08 08:06:54 UTC = 上海 16:06（周二）；洛杉矶是 00:06
    let t = Date(timeIntervalSince1970: 1796717214)
    #expect(L10n.shanghaiMenuBar(t) == "上海 12月8日 周二 16:06")
    let store = MemoryBool(true)
    let c = MenuBarClock(store: store, clock: { t })
    #expect(c.text == "上海 12月8日 周二 16:06")
    c.shown = false
    #expect(c.text == nil && store.value == false, "关掉后不显示，并存下来")
    #expect(MenuBarClock(store: store, clock: { t }).shown == false, "下次打开按存下的")
}

@Test func menuBarClockWaitsForNextMinute() {
    let w = MenuBarClock.secondsToNextMinute(Date(timeIntervalSince1970: 1796717214)) // 54 秒
    #expect(abs(w - 6.2) < 0.001)
    #expect(MenuBarClock.secondsToNextMinute(Date(timeIntervalSince1970: 1796717160)) > 60)
}

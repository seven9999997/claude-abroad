// 菜单栏图标旁边常驻显示上海时间（2026-12-08 用户要求）：系统时区跟着出口走，右上角的系统时钟显示的是出口所在地的时间，
// 系统时钟改不了显示的时区，所以出国自己在菜单栏上另显示一份。只是显示，不改系统时区和地区。开关在菜单栏的菜单里，默认开。
import Combine
import Foundation

@MainActor
public final class MenuBarClock: ObservableObject {
    /// 菜单栏上显不显示上海时间。
    @Published public var shown: Bool {
        didSet { store.value = shown }
    }
    /// 当前时间（每到整分钟更新一次）。
    @Published public private(set) var now: Date

    private let store: BoolSetting
    private let clock: () -> Date
    private var ticker: Task<Void, Never>?

    public init(store: BoolSetting, clock: @escaping () -> Date = Date.init) {
        self.store = store
        self.clock = clock
        self.shown = store.value
        self.now = clock()
    }

    /// 开始按整分钟刷新（重复调用无副作用）。
    public func start() {
        guard ticker == nil else { return }
        ticker = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { return }
                let wait = Self.secondsToNextMinute(self.clock())
                try? await Task.sleep(for: .seconds(wait))
                self.now = self.clock()
            }
        }
    }

    /// 菜单栏上的文字；关掉时为 nil。
    public var text: String? { shown ? L10n.shanghaiMenuBar(now) : nil }

    /// 到下一个整分钟还有几秒（多等 0.2 秒，确保跨过整分钟）。
    nonisolated static func secondsToNextMinute(_ d: Date) -> Double {
        let s = d.timeIntervalSince1970
        return 60 - s.truncatingRemainder(dividingBy: 60) + 0.2
    }
}

// 开机时自动打开（2026-12-08 用户要求）：用系统的登录项（SMAppService，实现在 ClaudeAbroad/SystemServices.swift），
// 让出国比大多数菜单栏应用先起来，菜单栏图标自然靠右。第一次启动时默认打开一次，之后按用户在设置里选的。
import Combine
import Foundation

/// 登录项在系统里的状态。
public enum LoginItemState: Equatable, Sendable {
    case on
    case off
    /// 已登记，但要用户在“系统设置 → 通用 → 登录项”里允许。
    case needsApproval
    /// 不是打包的应用（例如开发时直接运行），不支持。
    case unsupported
}

/// 系统登录项的接口（测试用假实现）。
public protocol LoginItemService: AnyObject {
    var state: LoginItemState { get }
    func setEnabled(_ on: Bool) throws
}

@MainActor
public final class LoginItemModel: ObservableObject {
    @Published public private(set) var state: LoginItemState
    /// 最近一次改动失败的原因（面向用户）；成功后清掉。
    @Published public private(set) var error: String?

    private let service: LoginItemService
    private let defaulted: BoolSetting

    /// defaulted：是否已经替用户默认打开过（只做一次，之后用户关掉了不再自动打开）。
    public init(service: LoginItemService, defaulted: BoolSetting) {
        self.service = service
        self.defaulted = defaulted
        state = service.state
    }

    /// 开关显示成开：已打开或等用户允许。
    public var isOn: Bool { state == .on || state == .needsApproval }

    /// 第一次启动时默认打开（只做一次）。
    public func applyDefault() {
        guard !defaulted.value, service.state != .unsupported else { return }
        defaulted.value = true
        if service.state == .off { set(true) }
    }

    public func set(_ on: Bool) {
        do {
            try service.setEnabled(on)
            error = nil
        } catch {
            self.error = L10n.loginItemFailed(on: on, reason: error.localizedDescription)
        }
        state = service.state
    }

    /// 回到前台等时机重新读一次（用户可能在系统设置里改过）。
    public func refresh() { state = service.state }
}

/// 测试用。
public final class FakeLoginItem: LoginItemService {
    public var state: LoginItemState
    public var failNext: Error?
    public private(set) var calls: [Bool] = []
    public init(state: LoginItemState = .off) { self.state = state }
    public func setEnabled(_ on: Bool) throws {
        calls.append(on)
        if let e = failNext { failNext = nil; throw e }
        state = on ? .on : .off
    }
}

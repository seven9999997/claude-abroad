// 系统服务的实现（m5-plan v2.9 决定 3）：系统通知和“打开 Claude”。会话和测试里不用它们（测试用 AbroadKit 里的空实现和假实现）。
// - 系统通知只有进程是打包的应用时才用（没有应用包的进程调用通知中心会直接崩溃）；
// - 打开 Claude 只在用户点了按钮时调用：通知上的按钮，或首页、菜单的“打开 Claude”（M6-4b；条件由状态给出）。
//   这里是打开应用的系统调用的唯一位置（源码检查固定）；
// - 诊断包的保存面板（补齐五）：只在用户点了“导出诊断包”时弹出，只写用户选的那一个文件；
// - 开机时自动打开（2026-12-08）：系统的登录项 SMAppService.mainApp，ServiceManagement 只在这里引入；
// - “Claude Code 账号”页的“在终端中打开”（设计 10.5）：只在用户点了按钮时让系统的“终端”打开 CCAccounts 写好的脚本。
import AbroadKit
import AppKit
import ServiceManagement
import UniformTypeIdentifiers
import UserNotifications

enum SystemServices {
    @MainActor static func makeNotifier() -> Notifier {
        let opener = WorkspaceClaudeOpener()
        let sender: NotificationSender
        switch NotificationBackend.choose(bundleURL: Bundle.main.bundleURL, bundleIdentifier: Bundle.main.bundleIdentifier) {
        case .system: sender = UserNotificationSender(opener: opener)
        case .null: sender = NullNotificationSender()
        }
        return Notifier(sender: sender, opener: opener, preference: UserPreferences())
    }
}

/// 打开 Claude 桌面版（只在用户点了按钮时调用）。
struct WorkspaceClaudeOpener: ClaudeOpener {
    static let bundleID = "com.anthropic.claudefordesktop"
    func openClaude() {
        guard let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: Self.bundleID) else { return }
        NSWorkspace.shared.openApplication(at: url, configuration: NSWorkspace.OpenConfiguration())
    }
}

/// 系统通知（UserNotifications）。第一次发送时才申请权限；点了“打开 Claude”按钮时调用 opener。
final class UserNotificationSender: NSObject, NotificationSender, UNUserNotificationCenterDelegate, @unchecked Sendable {
    static let category = "claude-abroad.region-ready"
    static let openAction = "open-claude"
    let opener: ClaudeOpener
    private var asked = false

    init(opener: ClaudeOpener) {
        self.opener = opener
        super.init()
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        let open = UNNotificationAction(identifier: Self.openAction, title: L10n.openClaude, options: [.foreground])
        center.setNotificationCategories([UNNotificationCategory(identifier: Self.category, actions: [open], intentIdentifiers: [])])
    }

    func send(_ n: AppNotification) {
        let center = UNUserNotificationCenter.current()
        let content = UNMutableNotificationContent()
        content.title = n.title
        content.body = n.body
        if n.offersOpenClaude { content.categoryIdentifier = Self.category }
        let req = UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil)
        if !asked {
            asked = true
            center.requestAuthorization(options: [.alert, .sound]) { ok, _ in if ok { center.add(req) } }
        } else {
            center.add(req)
        }
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse, withCompletionHandler done: @escaping () -> Void) {
        if response.actionIdentifier == Self.openAction { opener.openClaude() }
        done()
    }
}

/// 诊断包的系统保存面板（补齐五）。全应用唯一调用保存面板、唯一写用户文件的地方（源码检查固定）：只在用户点了
/// “导出诊断包”并在面板里选了位置之后，只写用户选的那一个文件；用户取消时什么都不写。
@MainActor
final class SavePanelDiagnosticsSaver: DiagnosticsSaver {
    func save(_ data: Data, suggestedName: String) async -> DiagnosticsSaveResult {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = suggestedName
        panel.allowedContentTypes = [.json]
        panel.canCreateDirectories = true
        guard panel.runModal() == .OK, let url = panel.url else { return .cancelled }
        do {
            try data.write(to: url, options: .atomic)
            return .saved(fileName: url.lastPathComponent)
        } catch {
            return .failed(reason: error.localizedDescription)
        }
    }
}

/// 让系统的“终端”打开 .command 脚本（CCAccounts 写好的、运行后自己删掉）。不启动子进程、不用 AppleScript。
enum TerminalLauncher {
    @MainActor
    static func open(_ url: URL) async -> String? {
        guard let app = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.Terminal") else { return L10n.ccNoTerminal }
        do {
            _ = try await NSWorkspace.shared.open([url], withApplicationAt: app, configuration: NSWorkspace.OpenConfiguration())
            return nil
        } catch {
            return error.localizedDescription
        }
    }
}

/// 系统的登录项（只登记本应用自己；不是打包的应用时不支持）。
final class SystemLoginItem: LoginItemService {
    var state: LoginItemState {
        guard Bundle.main.bundleURL.pathExtension == "app" else { return .unsupported }
        switch SMAppService.mainApp.status {
        case .enabled: return .on
        case .requiresApproval: return .needsApproval
        default: return .off
        }
    }

    func setEnabled(_ on: Bool) throws {
        guard state != .unsupported else { return }
        if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
    }
}

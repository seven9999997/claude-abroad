// “Claude Code 账号”页的视图模型（设计 10.5）：列出账号（默认账号在前）、新建、改备注、删除记录。
// 账号的文件由 CCAccounts 以当前用户读写，不经过后台服务；只为“第四道开着时托管设置会盖过各账号的代理变量”这一条提示读一次后台。
import AbroadAPI
import Foundation

public struct CCAccountRow: Sendable, Equatable, Identifiable {
    public var account: CCAccount
    public var configDir: String
    public var email: String?
    public var launch: String
    public var alias: String?
    /// “在终端中打开”时运行的命令。
    public var command: String
    /// 套在别的工具前面（abroad cc-account run <名字> -- <命令>）。
    public var wrap: String
    /// v0.75：这个账号的 settings.json 把代理指向第四道的本机代理。
    public var viaFallback: Bool = false
    public var id: String { account.id }
}

@MainActor
public final class CCAccountsModel: PageModel {
    /// 让终端打开脚本；失败时返回原因。
    public typealias TerminalOpener = @MainActor (URL) async -> String?

    public let store: CCAccounts
    private let openTerminal: TerminalOpener
    @Published public private(set) var rows: [CCAccountRow] = []
    /// 第四道开着且真的写了托管设置（“管所有”，会盖过各账号 settings.json 里的代理变量；只监听、测试模式不算）。
    @Published public private(set) var proxyOverrides = false
    /// 第四道（caibao 兜底）的状态；后台连不上时为 nil（页面不显示开关）。
    @Published public private(set) var claudeProxy: ClaudeProxyState?
    /// 完成一项操作后的提示。
    @Published public private(set) var info: String?

    // 新建账号的表单。
    @Published public var adding = false
    @Published public var formName = ""
    @Published public var formDir = ""
    @Published public var formNote = ""
    @Published public var formCopyFrom = "" // 空：不复制
    @Published public private(set) var formError: String?

    /// 等待确认删除的账号。
    @Published public var removing: CCAccount?
    /// 正在改备注的账号和草稿。
    @Published public var editingNote: CCAccount?
    @Published public var noteDraft = ""
    /// 正在改运行命令的账号和草稿。
    @Published public var editingCommand: CCAccount?
    @Published public var commandDraft = ""
    /// 展开了“命令行用法”的账号。
    @Published public var expanded: Set<String> = []

    public init(client: APIClient, store: CCAccounts = CCAccounts(), privileged: PrivilegedSession? = nil,
                openTerminal: @escaping TerminalOpener = { _ in L10n.ccNoTerminal }) {
        self.store = store
        self.openTerminal = openTerminal
        super.init(client: client, privileged: privileged)
    }

    override public func load() async {
        reloadRows()
        if case .ok(let st) = await client.status() {
            claudeProxy = ClaudeProxyState(launchControlOn: st.launchControl ?? (st.resolverLock != nil || st.claudeCode != nil), claudeCode: st.claudeCode)
        } else {
            claudeProxy = nil
        }
        proxyOverrides = claudeProxy?.managed ?? false
    }

    func reloadRows() {
        do {
            let f = try store.load()
            rows = store.all(f).map { a in
                let c = store.command(a, in: f)
                return CCAccountRow(account: a, configDir: store.configDir(a), email: store.loginEmail(a),
                                    launch: CCAccounts.launchCommand(a, command: c), alias: CCAccounts.aliasLine(a, command: c),
                                    command: c, wrap: CCAccounts.runCommand(a, c), viaFallback: store.viaFallback(a))
            }
            state = .loaded
        } catch {
            state = .failed(ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
    }

    /// 表单里数据目录的默认值（留空时用它）；名字还不合规时没有。
    public var formDirSuggestion: String? {
        let n = formName.trimmingCharacters(in: .whitespaces)
        guard CCAccounts.validName(n) == nil else { return nil }
        return store.expandDir(name: n, dir: "")
    }

    /// 数据目录输入框的占位：有默认值时就是它，否则说明默认的样子。
    public var formDirPlaceholder: String { formDirSuggestion ?? "~/.claude-<名字>" }

    /// 复制配置的来源（不复制、默认账号、其他账号）。
    public var copySources: [CCAccount] { rows.map(\.account) }

    public func startAdd() {
        formName = ""
        formDir = ""
        formNote = ""
        formCopyFrom = CCAccounts.defaultName
        formError = nil
        adding = true
    }

    @discardableResult
    public func submitAdd() -> Bool {
        do {
            let r = try store.add(name: formName.trimmingCharacters(in: .whitespaces), dir: formDir, note: formNote,
                                  copyFrom: formCopyFrom.isEmpty ? nil : formCopyFrom)
            adding = false
            formError = nil
            info = L10n.ccAdded(r.account.name, r.account.dir, r.copied)
            reloadRows()
            return true
        } catch {
            formError = (error as? CCAccountsError)?.text ?? error.localizedDescription
            return false
        }
    }

    public func confirmRemove() {
        guard let a = removing else { return }
        removing = nil
        do {
            let gone = try store.remove(a.name)
            info = L10n.ccRemoved(gone.name, gone.dir)
            notice = nil
        } catch {
            notice = Notice(kind: .error, text: ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
        reloadRows()
    }

    public func startNote(_ a: CCAccount) {
        noteDraft = a.note ?? ""
        editingNote = a
    }

    public func saveNote() {
        guard let a = editingNote else { return }
        editingNote = nil
        do {
            try store.setNote(a.name, noteDraft)
            notice = nil
        } catch {
            notice = Notice(kind: .error, text: ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
        reloadRows()
    }

    /// 在终端里用这个账号打开：run 为真时运行它的命令，否则只打开设好账号的 shell。
    public func openInTerminal(_ row: CCAccountRow, run: Bool) async {
        let script = CCAccounts.terminalScript(row.account, configDir: row.configDir, command: run ? row.command : nil)
        do {
            let url = try store.writeTerminalScript(script, name: row.account.name)
            if let err = await openTerminal(url) {
                store.removeTerminalScript(url)
                notice = Notice(kind: .error, text: ErrorText(raw: L10n.ccOpenTerminalFailed(err)))
            } else {
                notice = nil
            }
        } catch {
            notice = Notice(kind: .error, text: ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
    }

    public func startCommand(_ a: CCAccount) {
        commandDraft = rows.first { $0.id == a.id }?.command ?? CCAccounts.defaultCommand
        editingCommand = a
    }

    public func saveCommand() {
        guard let a = editingCommand else { return }
        editingCommand = nil
        do {
            try store.setCommand(a.name, commandDraft)
            notice = nil
        } catch {
            notice = Notice(kind: .error, text: ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
        reloadRows()
    }

    public func toggleExpanded(_ id: String) {
        if expanded.contains(id) { expanded.remove(id) } else { expanded.insert(id) }
    }

    /// 显示用的路径：家目录换成 ~。
    public func display(_ path: String) -> String {
        path == store.home ? "~" : path.hasPrefix(store.home + "/") ? "~" + path.dropFirst(store.home.count) : path
    }

    /// 第四道的开关：先弹确认框（后果写在里面），用户点“执行”后经系统密码框执行；完成后重新读状态。
    public func setClaudeProxy(_ on: Bool) async {
        guard let c = claudeProxy, c.switchShown, c.enabled != on else { return }
        await userTappedPrivileged(.claudeProxy(on: on))
    }

    /// 这个账号经不经第四道联网（改它自己的 settings.json，以当前用户身份，不经后台、不要密码）。
    public func setViaFallback(_ row: CCAccountRow, _ on: Bool) {
        guard row.viaFallback != on else { return }
        do {
            try store.setViaFallback(row.account.name, on)
            notice = nil
            info = on ? L10n.ccViaFallbackDone(row.account.name, store.settingsPath(row.account)) : L10n.ccViaFallbackUndone(row.account.name)
        } catch {
            notice = Notice(kind: .error, text: ErrorText(raw: (error as? CCAccountsError)?.text ?? error.localizedDescription))
        }
        reloadRows()
    }

    public func dismissInfo() { info = nil }
}

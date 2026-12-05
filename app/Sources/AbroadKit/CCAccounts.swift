// Claude Code 多账号（设计 10.5，G11）：每个账号一个数据目录，启动时用 CLAUDE_CONFIG_DIR 指定。
// 和命令行的 internal/ccaccounts（Go）读写同一份记录、规则一一对应；两边的测试共用 testdata/ccaccounts 的样例。
//   - “默认”账号总是存在（~/.claude、~/.claude.json），不进记录、删不掉；
//   - 记录在 ~/Library/Application Support/ClaudeAbroad/claude-code-accounts.json（目录 0700、文件 0600、原子写入）；
//   - 只管目录和启动命令：不读、不复制登录凭证和钥匙串，不结束任何进程；删除账号只删记录，不删数据目录。
// 账号目录 0700、拒绝符号链接，取自 claude-switcher MIT 时期的版本（1d8103f7，见 licenses/claude-switcher-MIT.txt）。
import Foundation

public struct CCAccount: Codable, Sendable, Equatable, Identifiable {
    public var name: String
    public var dir: String // 绝对路径；默认账号为空
    public var note: String?
    public var created: String?
    /// 应用里“在终端中打开”时运行的命令（nil 就是 claude）。
    public var command: String?
    public var id: String { name.lowercased() }
    public var isDefault: Bool { dir.isEmpty }

    public init(name: String, dir: String, note: String? = nil, created: String? = nil, command: String? = nil) {
        self.name = name
        self.dir = dir
        self.note = note
        self.created = created
        self.command = command
    }

    public static let defaultAccount = CCAccount(name: CCAccounts.defaultName, dir: "")
}

public struct CCAccountsFile: Codable, Sendable, Equatable {
    public var version: Int
    public var accounts: [CCAccount]
    /// 默认账号的 command（默认账号不进 accounts）。
    public var defaultCommand: String?
    /// v0.75：打开“经第四道联网”之前，账号 settings.json 的 env 里原有的代理变量（键是小写的账号名，默认账号是 default）；
    /// 关掉时按它还原。
    public var proxyBackups: [String: [String: String]]?

    public init(version: Int, accounts: [CCAccount], defaultCommand: String? = nil, proxyBackups: [String: [String: String]]? = nil) {
        self.version = version
        self.accounts = accounts
        self.defaultCommand = defaultCommand
        self.proxyBackups = proxyBackups
    }

    enum CodingKeys: String, CodingKey {
        case version, accounts
        case defaultCommand = "default_command"
        case proxyBackups = "proxy_backups"
    }
}

public struct CCAccountsError: Error, Equatable, Sendable {
    public var text: String
    init(_ action: String, _ reason: String, _ next: String) { text = action + "失败：" + reason + "。" + next }
}

/// 新建账号的结果。
public struct CCAddResult: Sendable, Equatable {
    public var account: CCAccount
    public var createdDir: Bool
    public var copied: [String]
}

public struct CCAccounts: Sendable {
    public static let version = 1
    public static let defaultName = "default"
    public static let envVar = "CLAUDE_CONFIG_DIR"
    public static let storeRel = "Library/Application Support/ClaudeAbroad/claude-code-accounts.json"
    /// 新建时可以复制的配置类的项（和 Go 的 CopyItems 相同）。
    public static let copyItems = ["settings.json", "CLAUDE.md", "keybindings.json", "agents", "commands", "skills", "output-styles"]

    /// 设了就会盖过各账号自己的登录的环境变量（和 Go 的 BlockingEnv 相同）。
    public static let blockingEnv = ["ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK",
                                     "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY", "ANTHROPIC_PROFILE"]
    /// “在终端中打开”不指定命令时运行的。
    public static let defaultCommand = "claude"

    public let home: String
    public let storePath: String
    /// “在终端中打开”的临时脚本放在这里（脚本运行后自己删掉）。
    public let launchDir: String

    public init(home: String = NSHomeDirectory(), storePath: String? = nil, launchDir: String? = nil) {
        self.home = (home as NSString).standardizingPath
        self.storePath = storePath ?? (self.home as NSString).appendingPathComponent(Self.storeRel)
        self.launchDir = launchDir ?? (NSTemporaryDirectory() as NSString).appendingPathComponent("claude-abroad-launch")
    }

    private var fm: FileManager { FileManager.default }

    // MARK: 记录

    public func load() throws -> CCAccountsFile {
        guard let data = fm.contents(atPath: storePath) else {
            if fm.fileExists(atPath: storePath) { throw CCAccountsError("读取 Claude Code 账号记录", "读不了 " + storePath, "检查它的权限后重试") }
            return CCAccountsFile(version: Self.version, accounts: [])
        }
        let f: CCAccountsFile
        do { f = try JSONDecoder().decode(CCAccountsFile.self, from: data) } catch {
            throw CCAccountsError("读取 Claude Code 账号记录", "文件不是有效的 JSON", "修正或移走 " + storePath + " 后重试（数据目录不受影响）")
        }
        guard f.version == Self.version else {
            throw CCAccountsError("读取 Claude Code 账号记录", "格式版本是 \(f.version)，这个版本只认 \(Self.version)", "升级 Claude 出国后重试")
        }
        return f
    }

    public func save(_ f: CCAccountsFile) throws {
        var f = f
        f.version = Self.version
        let enc = JSONEncoder()
        enc.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        var data = try enc.encode(f)
        data.append(0x0A)
        let dir = (storePath as NSString).deletingLastPathComponent
        do {
            try fm.createDirectory(atPath: dir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            let tmp = (dir as NSString).appendingPathComponent(".claude-code-accounts-\(UUID().uuidString)")
            guard fm.createFile(atPath: tmp, contents: data, attributes: [.posixPermissions: 0o600]) else {
                throw CCAccountsError("保存 Claude Code 账号记录", "写不了 " + dir, "检查它的权限和磁盘空间后重试")
            }
            if rename(tmp, storePath) != 0 {
                try? fm.removeItem(atPath: tmp)
                throw CCAccountsError("保存 Claude Code 账号记录", "改名失败（" + String(cString: strerror(errno)) + "）", "检查 " + dir + " 的权限后重试")
            }
        } catch let e as CCAccountsError {
            throw e
        } catch {
            throw CCAccountsError("保存 Claude Code 账号记录", error.localizedDescription, "检查 " + dir + " 的权限后重试")
        }
    }

    /// 默认账号在前、其余按名字排序。
    public func all(_ f: CCAccountsFile) -> [CCAccount] {
        [CCAccount.defaultAccount] + f.accounts.sorted { $0.name.lowercased() < $1.name.lowercased() }
    }

    public func find(_ f: CCAccountsFile, _ name: String) -> CCAccount? {
        if name.caseInsensitiveCompare(Self.defaultName) == .orderedSame { return .defaultAccount }
        return f.accounts.first { $0.name.caseInsensitiveCompare(name) == .orderedSame }
    }

    // MARK: 检查

    public static func validName(_ name: String) -> String? {
        let ok = !name.isEmpty && name.count <= 32 && name.unicodeScalars.allSatisfy { s in
            (s.isASCII && (CharacterSet.alphanumerics.contains(s) || s == "-" || s == "_"))
        }
        if !ok { return "名字只能是 1–32 个字母、数字、- 或 _" }
        if name.caseInsensitiveCompare(defaultName) == .orderedSame { return "default 是默认账号的名字" }
        return nil
    }

    /// 绝对路径（~ 展开、清理）；空串时用 ~/.claude-<名字>。不是绝对路径时为 nil。
    public func expandDir(name: String, dir: String) -> String? {
        var d = dir.trimmingCharacters(in: .whitespacesAndNewlines)
        if d.isEmpty { d = (home as NSString).appendingPathComponent(".claude-" + name) }
        if d == "~" { d = home } else if d.hasPrefix("~/") { d = (home as NSString).appendingPathComponent(String(d.dropFirst(2))) }
        guard d.hasPrefix("/") else { return nil }
        return Self.clean(d)
    }

    static func clean(_ p: String) -> String {
        var parts: [String] = []
        for c in p.split(separator: "/", omittingEmptySubsequences: true) {
            if c == "." { continue }
            if c == ".." { if !parts.isEmpty { parts.removeLast() }; continue }
            parts.append(String(c))
        }
        return "/" + parts.joined(separator: "/")
    }

    /// p 等于 dir 或在 dir 里面。
    static func within(_ p: String, _ dir: String) -> Bool {
        p == dir || p.hasPrefix(dir == "/" ? "/" : dir + "/")
    }

    // MARK: 增删改

    public func add(name: String, dir: String, note: String, copyFrom: String?, now: Date = Date()) throws -> CCAddResult {
        let action = "添加 Claude Code 账号"
        if let r = Self.validName(name) { throw CCAccountsError(action, r, "换一个名字后重试") }
        var f = try load()
        if find(f, name) != nil { throw CCAccountsError(action, "已经有叫 " + name + " 的账号", "换一个名字后重试") }
        guard let d = expandDir(name: name, dir: dir) else { throw CCAccountsError(action, "数据目录要写绝对路径（可以用 ~ 开头）", "改成绝对路径后重试") }
        if Self.within(home, d) { throw CCAccountsError(action, "数据目录不能是家目录或它的上级", "换一个目录后重试") }
        let def = (home as NSString).appendingPathComponent(".claude")
        if Self.within(d, def) || Self.within(def, d) { throw CCAccountsError(action, "数据目录不能是默认账号的 ~/.claude，也不能和它互相包含", "换一个目录后重试") }
        for a in f.accounts where Self.within(d, a.dir) || Self.within(a.dir, d) {
            throw CCAccountsError(action, "数据目录和账号 " + a.name + " 的目录相同或互相包含", "换一个目录后重试")
        }
        var src: String?
        if let cf = copyFrom, !cf.isEmpty {
            guard let from = find(f, cf) else { throw CCAccountsError(action, "没有叫 " + cf + " 的账号可以复制配置", "选一个已有的账号") }
            src = configDir(from)
        }
        let created = try ensureDir(d)
        var copied: [String] = []
        if let src { copied = try copyConfig(from: src, to: d) }
        let iso = ISO8601DateFormatter()
        iso.formatOptions = [.withInternetDateTime]
        let trimmed = note.trimmingCharacters(in: .whitespacesAndNewlines)
        let acc = CCAccount(name: name, dir: d, note: trimmed.isEmpty ? nil : trimmed, created: iso.string(from: now))
        f.accounts.append(acc)
        try save(f)
        return CCAddResult(account: acc, createdDir: created, copied: copied)
    }

    private func ensureDir(_ d: String) throws -> Bool {
        let action = "添加 Claude Code 账号"
        if let attrs = try? fm.attributesOfItem(atPath: d) {
            let type = attrs[.type] as? FileAttributeType
            if type == .typeSymbolicLink { throw CCAccountsError(action, d + " 是符号链接", "换一个真实的目录后重试") }
            if type != .typeDirectory { throw CCAccountsError(action, d + " 已经存在，而且不是目录", "换一个目录后重试") }
            if (attrs[.ownerAccountID] as? NSNumber)?.uint32Value != getuid() { throw CCAccountsError(action, d + " 不属于当前用户", "换一个自己的目录后重试") }
            return false
        }
        let parent = (d as NSString).deletingLastPathComponent
        if (try? fm.attributesOfItem(atPath: parent))?[.type] as? FileAttributeType == .typeSymbolicLink {
            throw CCAccountsError(action, "上级目录 " + parent + " 是符号链接", "换一个真实的目录后重试")
        }
        do {
            try fm.createDirectory(atPath: parent, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o755])
            try fm.createDirectory(atPath: d, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
        } catch {
            throw CCAccountsError(action, "建不了 " + d + "（" + error.localizedDescription + "）", "检查 " + parent + " 的权限后重试")
        }
        return true
    }

    /// 把 copyItems 里 src 有、dst 没有的项复制过去（目标已有的不覆盖，符号链接跳过）。
    public func copyConfig(from src: String, to dst: String) throws -> [String] {
        var copied: [String] = []
        for item in Self.copyItems {
            let from = (src as NSString).appendingPathComponent(item), to = (dst as NSString).appendingPathComponent(item)
            guard let attrs = try? fm.attributesOfItem(atPath: from), attrs[.type] as? FileAttributeType != .typeSymbolicLink else { continue }
            if (try? fm.attributesOfItem(atPath: to)) != nil { continue }
            do { try copyTree(from, to) } catch {
                throw CCAccountsError("复制 " + item, error.localizedDescription, "检查 " + src + " 和 " + dst + " 的权限后重试（已复制的项保留）")
            }
            copied.append(item)
        }
        return copied
    }

    /// 只复制普通文件和目录（符号链接、特殊文件跳过）；目录 0700，文件只给属主。
    private func copyTree(_ from: String, _ to: String) throws {
        let attrs = try fm.attributesOfItem(atPath: from)
        switch attrs[.type] as? FileAttributeType {
        case .typeDirectory?:
            try fm.createDirectory(atPath: to, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
            for child in try fm.contentsOfDirectory(atPath: from) {
                try copyTree((from as NSString).appendingPathComponent(child), (to as NSString).appendingPathComponent(child))
            }
        case .typeRegular?:
            let perm = ((attrs[.posixPermissions] as? NSNumber)?.intValue ?? 0o600) & 0o700 | 0o600
            guard let data = fm.contents(atPath: from) else { throw CCAccountsError("复制", "读不了 " + from, "检查权限") }
            if fm.fileExists(atPath: to) { throw CCAccountsError("复制", to + " 已经存在", "检查后重试") }
            guard fm.createFile(atPath: to, contents: data, attributes: [.posixPermissions: perm]) else { throw CCAccountsError("复制", "写不了 " + to, "检查权限") }
        default:
            return
        }
    }

    /// 删记录（不删数据目录）。
    public func remove(_ name: String) throws -> CCAccount {
        if name.caseInsensitiveCompare(Self.defaultName) == .orderedSame {
            throw CCAccountsError("删除 Claude Code 账号", "默认账号删不掉", "它就是 ~/.claude，不需要删除")
        }
        var f = try load()
        guard let i = f.accounts.firstIndex(where: { $0.name.caseInsensitiveCompare(name) == .orderedSame }) else {
            throw CCAccountsError("删除 Claude Code 账号", "没有叫 " + name + " 的账号", "刷新后重试")
        }
        let a = f.accounts.remove(at: i)
        try save(f)
        return a
    }

    public func setNote(_ name: String, _ note: String) throws {
        var f = try load()
        guard let i = f.accounts.firstIndex(where: { $0.name.caseInsensitiveCompare(name) == .orderedSame }) else {
            throw CCAccountsError("修改备注", "没有叫 " + name + " 的账号（默认账号没有备注）", "刷新后重试")
        }
        let t = note.trimmingCharacters(in: .whitespacesAndNewlines)
        f.accounts[i].note = t.isEmpty ? nil : t
        try save(f)
    }

    /// 改“在终端中打开”时运行的命令（留空或 claude 就恢复默认）。默认账号的存在文件顶层。
    public func setCommand(_ name: String, _ command: String) throws {
        var f = try load()
        let t = command.trimmingCharacters(in: .whitespacesAndNewlines)
        let v: String? = (t.isEmpty || t == Self.defaultCommand) ? nil : t
        if name.caseInsensitiveCompare(Self.defaultName) == .orderedSame {
            f.defaultCommand = v
        } else {
            guard let i = f.accounts.firstIndex(where: { $0.name.caseInsensitiveCompare(name) == .orderedSame }) else {
                throw CCAccountsError("修改运行的命令", "没有叫 " + name + " 的账号", "刷新后重试")
            }
            f.accounts[i].command = v
        }
        try save(f)
    }

    /// 这个账号“在终端中打开”时运行的命令。
    public func command(_ a: CCAccount, in f: CCAccountsFile) -> String {
        (a.isDefault ? f.defaultCommand : a.command) ?? Self.defaultCommand
    }

    // MARK: 经 caibao 联网（v0.75 的“经第四道联网”；v0.78 起第四道就是 caibao）

    /// 写进 settings.json 的代理变量（大小写各一份）。
    public static let proxyVars = ["https_proxy", "HTTPS_PROXY", "http_proxy", "HTTP_PROXY", "no_proxy", "NO_PROXY"]
    /// 和 caibao initenv 写的 NO_PROXY 相同。
    public static let caibaoNoProxy = "localhost,127.0.0.1,::1,0.0.0.0,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,.local"
    /// v0.75–v0.77 写过的第四道（abroadd 的 47821，v0.78 删除）：只为认出来、关掉时还原。
    static let legacyProxyURL = "http://127.0.0.1:47821"
    static let legacyNoProxy = "localhost,127.0.0.1,::1"

    /// caibao 本地代理的地址（和 caibao 的 localProxyURL 相同：http://caibao:<口令>@<listen>）。
    /// 读 caibao 自己的 ~/.claude-proxy/caibao.json（只读）；没装、读不了时给面向用户的话。
    public func caibaoProxyURL(action: String) throws -> String {
        let p = (Caibao.installDir(home: home) as NSString).appendingPathComponent("caibao.json")
        guard let data = fm.contents(atPath: p),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw CCAccountsError(action, "读不到 caibao 的配置 " + p, "先在账号页安装 caibao")
        }
        guard let pass = obj["local_password"] as? String, !pass.isEmpty,
              pass.rangeOfCharacter(from: CharacterSet(charactersIn: "@/:#?% \n")) == nil else {
            throw CCAccountsError(action, "caibao 的配置里没有本地代理口令", "在账号页重新安装 caibao")
        }
        var listen = "127.0.0.1:\(Caibao.agentPort)"
        if let l = obj["listen"] as? String, !l.isEmpty {
            guard l.hasPrefix("127.0.0.1:"), Int(l.dropFirst("127.0.0.1:".count)) != nil else {
                throw CCAccountsError(action, "caibao 的本地代理地址不是 127.0.0.1", "检查 caibao.json 的 listen")
            }
            listen = l
        }
        return "http://caibao:" + pass + "@" + listen
    }

    /// 这个值是不是我们写的（caibao 的或旧的第四道的）：关掉时只撤这些。
    static func isOurs(_ v: String, key: String) -> Bool {
        if key.lowercased() == "no_proxy" { return v == caibaoNoProxy || v == legacyNoProxy }
        return v == legacyProxyURL || v.hasPrefix("http://caibao:") && v.contains("@127.0.0.1:")
    }

    /// 这个账号的 settings.json（默认账号是 ~/.claude/settings.json）。
    public func settingsPath(_ a: CCAccount) -> String { (configDir(a) as NSString).appendingPathComponent("settings.json") }

    private func proxyEnv(_ a: CCAccount) -> [String: Any]? {
        guard let data = fm.contents(atPath: settingsPath(a)),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return nil }
        return obj["env"] as? [String: Any]
    }

    /// 这个账号经 caibao 联网：settings.json 的 env 里 HTTPS_PROXY（或 https_proxy）指向 caibao 的本地代理。
    public func viaCaibao(_ a: CCAccount) -> Bool {
        guard let env = proxyEnv(a) else { return false }
        return ["HTTPS_PROXY", "https_proxy"].contains { k in (env[k] as? String).map { Self.isOurs($0, key: k) && $0 != Self.legacyProxyURL } ?? false }
    }

    /// 还指向已经删掉的第四道（47821）：v0.78 之前打开过开关、还没改过来的账号。
    public func viaLegacyFallback(_ a: CCAccount) -> Bool {
        guard let env = proxyEnv(a) else { return false }
        return (env["HTTPS_PROXY"] as? String) == Self.legacyProxyURL || (env["https_proxy"] as? String) == Self.legacyProxyURL
    }

    /// 打开或关掉“经 caibao 联网”：改这个账号自己的 settings.json 的 env（只动那六个代理变量，别的键原样保留）。
    /// 打开前把原有的代理变量记进账号记录，关掉时还原；关掉时只撤我们写的值（被用户改过的变量不动）。
    public func setViaCaibao(_ name: String, _ on: Bool) throws {
        let action = on ? "让账号经 caibao 联网" : "让账号不再经 caibao 联网"
        var f = try load()
        let caibaoURL = on ? try caibaoProxyURL(action: action) : ""
        let ours = { (k: String) in k.lowercased() == "no_proxy" ? Self.caibaoNoProxy : caibaoURL }
        guard let a = find(f, name) else { throw CCAccountsError(action, "没有叫 " + name + " 的账号", "刷新后重试") }
        let path = settingsPath(a), key = a.name.lowercased()
        var obj: [String: Any] = [:]
        var perm = 0o600
        if let attrs = try? fm.attributesOfItem(atPath: path) {
            if attrs[.type] as? FileAttributeType == .typeSymbolicLink {
                throw CCAccountsError(action, path + " 是符号链接，不替你改它指向的文件", "在它指向的文件的 env 里自己加或删代理变量")
            }
            perm = ((attrs[.posixPermissions] as? NSNumber)?.intValue ?? 0o600) & 0o777
            guard let data = fm.contents(atPath: path) else { throw CCAccountsError(action, "读不了 " + path, "检查它的权限后重试") }
            if !data.isEmpty {
                guard let o = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
                    throw CCAccountsError(action, path + " 不是有效的 JSON", "修正后重试（Claude Code 也读不了它）")
                }
                obj = o
            }
        } else if !on {
            return
        }
        if obj["env"] != nil && !(obj["env"] is [String: Any]) {
            throw CCAccountsError(action, path + " 里的 env 不是对象", "修正后重试")
        }
        var env = obj["env"] as? [String: Any] ?? [:]
        var backups = f.proxyBackups ?? [:]
        if on {
            if Self.proxyVars.allSatisfy({ (env[$0] as? String) == ours($0) }) && backups[key] != nil { return }
            var old: [String: String] = [:]
            for v in Self.proxyVars {
                if let cur = env[v] as? String, !Self.isOurs(cur, key: v) { old[v] = cur }
            }
            if backups[key] == nil { backups[key] = old }
            f.proxyBackups = backups
            try save(f) // 先记下原值，写 settings 失败时还能还原
            for v in Self.proxyVars { env[v] = ours(v) }
        } else {
            let old = backups[key] ?? [:]
            for v in Self.proxyVars {
                if let cur = env[v] as? String, Self.isOurs(cur, key: v) { env[v] = old[v] }
            }
        }
        if env.isEmpty { obj.removeValue(forKey: "env") } else { obj["env"] = env }
        try writeSettings(obj, to: path, perm: perm, action: action)
        if !on {
            backups.removeValue(forKey: key)
            f.proxyBackups = backups.isEmpty ? nil : backups
            try save(f)
        }
    }

    private func writeSettings(_ obj: [String: Any], to path: String, perm: Int, action: String) throws {
        let dir = (path as NSString).deletingLastPathComponent
        guard var data = try? JSONSerialization.data(withJSONObject: obj, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]) else {
            throw CCAccountsError(action, "生成 settings.json 失败", "重试")
        }
        data.append(0x0A)
        var isDir: ObjCBool = false
        guard fm.fileExists(atPath: dir, isDirectory: &isDir), isDir.boolValue else {
            throw CCAccountsError(action, "数据目录 " + dir + " 不在", "先用这个账号运行一次 claude，或重新添加账号")
        }
        let tmp = (dir as NSString).appendingPathComponent(".settings-\(UUID().uuidString).json")
        guard fm.createFile(atPath: tmp, contents: data, attributes: [.posixPermissions: perm]) else {
            throw CCAccountsError(action, "写不了 " + dir, "检查它的权限和磁盘空间后重试")
        }
        if rename(tmp, path) != 0 {
            try? fm.removeItem(atPath: tmp)
            throw CCAccountsError(action, "改名失败（" + String(cString: strerror(errno)) + "）", "检查 " + dir + " 的权限后重试")
        }
    }

    // MARK: 在终端中打开

    /// 在终端里运行的脚本：先删掉自己；环境里有会盖过登录的变量就停下；设好（默认账号是去掉）CLAUDE_CONFIG_DIR，
    /// 到家目录，run 时经用户的 shell 运行 command（能用 .zshrc 里的别名），之后留在设好账号的 shell 里。
    public static func terminalScript(_ a: CCAccount, configDir: String, command: String?) -> String {
        let shell = "\"${SHELL:-/bin/zsh}\""
        var l = [
            "#!/bin/sh",
            "# Claude 出国：用 Claude Code 账号 " + a.name + " 打开终端。这个文件运行后自己删掉。",
            "rm -f -- \"$0\"",
            "bad=\"\"",
            "for v in " + blockingEnv.joined(separator: " ") + "; do",
            "  eval \"val=\\${$v:-}\"",
            "  if [ -n \"$val\" ]; then bad=\"$bad $v\"; fi",
            "done",
            "if [ -n \"$bad\" ]; then",
            "  echo \"按账号打开失败：环境里设了$bad，它会盖过各账号自己的登录，账号就分不开了。从 shell 配置里去掉后重新打开。\"",
            "  exit 1",
            "fi",
            a.isDefault ? "unset " + envVar : "export " + envVar + "=" + shellQuote(a.dir),
            "cd \"$HOME\" || exit 1",
            "printf '%s\\n' " + shellQuote("Claude Code 账号 " + a.name + "（数据目录 " + configDir + "）"),
        ]
        if let command {
            l += ["cmd=" + shellQuote(command), "printf '%s\\n' \"运行：$cmd\"", shell + " -ic \"$cmd\"",
                  "printf '%s\\n' " + shellQuote("已退出。这个窗口里仍是账号 " + a.name + "，可以接着运行 claude。")]
        } else {
            l += ["printf '%s\\n' " + shellQuote("这个窗口里已经设好账号 " + a.name + "：cd 到项目目录后运行 claude。")]
        }
        l.append("exec " + shell + " -i")
        return l.joined(separator: "\n") + "\n"
    }

    /// 把脚本写到 launchDir（目录 0700、脚本 0700），顺手清掉 10 分钟前没运行掉的旧脚本。
    public func writeTerminalScript(_ script: String, name: String, now: Date = Date()) throws -> URL {
        do {
            try fm.createDirectory(atPath: launchDir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
            for old in (try? fm.contentsOfDirectory(atPath: launchDir)) ?? [] where old.hasSuffix(".command") {
                let p = (launchDir as NSString).appendingPathComponent(old)
                if let m = (try? fm.attributesOfItem(atPath: p))?[.modificationDate] as? Date, now.timeIntervalSince(m) > 600 {
                    try? fm.removeItem(atPath: p)
                }
            }
            let p = (launchDir as NSString).appendingPathComponent("claude-" + name.lowercased() + "-" + UUID().uuidString.prefix(8) + ".command")
            guard fm.createFile(atPath: p, contents: Data(script.utf8), attributes: [.posixPermissions: 0o700]) else {
                throw CCAccountsError("在终端中打开", "写不了 " + launchDir, "检查临时目录的权限和磁盘空间后重试")
            }
            return URL(fileURLWithPath: p)
        } catch let e as CCAccountsError {
            throw e
        } catch {
            throw CCAccountsError("在终端中打开", error.localizedDescription, "检查临时目录的权限后重试")
        }
    }

    public func removeTerminalScript(_ url: URL) { try? fm.removeItem(at: url) }

    /// 只读：path 是不是可执行文件（caibao 装没装，v0.77）。
    public func isExecutable(_ path: String) -> Bool { fm.isExecutableFile(atPath: path) }

    // MARK: 查询和命令

    /// 实际的配置目录（默认账号是 ~/.claude）。
    public func configDir(_ a: CCAccount) -> String { a.isDefault ? (home as NSString).appendingPathComponent(".claude") : a.dir }

    /// 只读 .claude.json 里 oauthAccount.emailAddress（读不到时为 nil）。不碰凭证和钥匙串。
    public func loginEmail(_ a: CCAccount) -> String? {
        let p = a.isDefault ? (home as NSString).appendingPathComponent(".claude.json") : (a.dir as NSString).appendingPathComponent(".claude.json")
        guard let data = fm.contents(atPath: p),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let oa = obj["oauthAccount"] as? [String: Any], let e = oa["emailAddress"] as? String, !e.isEmpty else { return nil }
        return e
    }

    public static func shellQuote(_ s: String) -> String { "'" + s.replacingOccurrences(of: "'", with: "'\\''") + "'" }

    /// 用这个账号运行 command 的一行命令（默认账号不设变量）。
    public static func launchCommand(_ a: CCAccount, command: String = defaultCommand) -> String {
        a.isDefault ? command : envVar + "=" + shellQuote(a.dir) + " " + command
    }

    /// 别名一行（默认账号没有）：claude-<名字> 运行这个账号记录的命令。
    public static func aliasLine(_ a: CCAccount, command: String = defaultCommand) -> String? {
        if a.isDefault { return nil }
        let head = "alias claude-" + a.name.lowercased() + "="
        if (a.dir + command).rangeOfCharacter(from: CharacterSet(charactersIn: "\"$`\\'")) == nil {
            return head + "\"" + envVar + "='" + a.dir + "' " + command + "\""
        }
        return head + shellQuote(envVar + "=" + shellQuote(a.dir) + " " + command)
    }

    /// 套在别的启动工具前面的命令。
    public static func runCommand(_ a: CCAccount, _ tool: String) -> String {
        "abroad cc-account run " + a.name + " -- " + tool
    }
}

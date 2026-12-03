// Claude Code 多账号（设计 10.5）：和 Go 的 internal/ccaccounts 共用样例、规则一一对应；页面模型。
import AbroadAPI
import Foundation
import Testing
@testable import AbroadKit

private func tempHome() throws -> String {
    let d = FileManager.default.temporaryDirectory.appendingPathComponent("cc-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
    return d.resolvingSymlinksInPath().path
}

private func write(_ p: String, _ body: String) throws {
    try FileManager.default.createDirectory(atPath: (p as NSString).deletingLastPathComponent, withIntermediateDirectories: true)
    try body.write(toFile: p, atomically: true, encoding: .utf8)
}

private func perm(_ p: String) -> Int {
    ((try? FileManager.default.attributesOfItem(atPath: p))?[.posixPermissions] as? NSNumber)?.intValue ?? -1
}

/// 和 Go 共用的样例：读得出、写回后再读一样；Go 写出的格式（键名）Swift 也认。
@Test func ccSharedFixture() throws {
    let store = CCAccounts(home: "/Users/alice", storePath: repoRoot.appendingPathComponent("testdata/ccaccounts/accounts-v1.json").path)
    let f = try store.load()
    #expect(f.accounts == [
        CCAccount(name: "caibao", dir: "/Users/alice/.claude-caibao", note: "经 caibao 用", created: "2026-12-02T08:00:00Z", command: "caibaoai run"),
        CCAccount(name: "Work_2", dir: "/Volumes/Data/claude/work2", note: nil, created: "2026-12-02T09:30:00Z"),
    ])
    #expect(f.defaultCommand == "claude --continue")
    #expect(store.all(f).map(\.name) == ["default", "caibao", "Work_2"])
    #expect(store.all(f).map { store.command($0, in: f) } == ["claude --continue", "caibaoai run", "claude"])
    #expect(store.find(f, "work_2")?.dir == "/Volumes/Data/claude/work2" && store.find(f, "DEFAULT")?.isDefault == true)
    let out = CCAccounts(home: try tempHome())
    try out.save(f)
    #expect(try out.load() == f)
    #expect(perm(out.storePath) == 0o600 && perm((out.storePath as NSString).deletingLastPathComponent) == 0o700)
}

@Test func ccLoadMissingAndBad() throws {
    let s = CCAccounts(home: try tempHome())
    #expect(try s.load().accounts.isEmpty)
    try write(s.storePath, "{")
    #expect(throws: CCAccountsError.self) { try s.load() }
    try write(s.storePath, #"{"version":2,"accounts":[]}"#)
    do { _ = try s.load(); Issue.record("新格式应拒绝") } catch let e as CCAccountsError { #expect(e.text.contains("格式版本是 2")) }
}

@Test func ccAddAndRejects() throws {
    let home = try tempHome()
    let s = CCAccounts(home: home)
    let r = try s.add(name: "caibao", dir: "", note: " 经 caibao 用 ", copyFrom: nil, now: Date(timeIntervalSince1970: 1_764_662_400))
    #expect(r.account.dir == home + "/.claude-caibao" && r.createdDir && r.account.note == "经 caibao 用" && r.account.created == "2025-12-02T08:00:00Z")
    #expect(perm(r.account.dir) == 0o700)
    try FileManager.default.createDirectory(atPath: home + "/data/work", withIntermediateDirectories: true)
    let w = try s.add(name: "work", dir: "~/data/work", note: "", copyFrom: nil)
    #expect(w.account.dir == home + "/data/work" && !w.createdDir && w.account.note == nil)

    try FileManager.default.createSymbolicLink(atPath: home + "/link", withDestinationPath: NSTemporaryDirectory())
    try write(home + "/file", "")
    let cases: [(String, String, String?, String)] = [
        ("bad name", "", nil, "名字只能是"), (String(repeating: "a", count: 33), "", nil, "名字只能是"), ("名字", "", nil, "名字只能是"),
        ("Default", "", nil, "默认账号的名字"), ("CAIBAO", "", nil, "已经有叫"), ("x", "relative/dir", nil, "绝对路径"),
        ("x", "~/.claude", nil, "~/.claude"), ("x", "~/.claude/sub", nil, "~/.claude"), ("x", "~", nil, "家目录"), ("x", "/", nil, "家目录"),
        ("x", "~/.claude-caibao", nil, "账号 caibao"), ("x", "~/.claude-caibao/inner", nil, "账号 caibao"),
        ("x", home + "/link", nil, "符号链接"), ("x", home + "/link/sub", nil, "符号链接"), ("x", home + "/file", nil, "不是目录"),
        ("x", "", "nobody", "没有叫 nobody"),
    ]
    for (name, dir, from, want) in cases {
        do { _ = try s.add(name: name, dir: dir, note: "", copyFrom: from); Issue.record("应拒绝 \(name) \(dir)") } catch let e as CCAccountsError {
            #expect(e.text.contains(want), "\(name) \(dir)：\(e.text)")
        }
    }
    #expect(try s.load().accounts.count == 2)
    #expect(!FileManager.default.fileExists(atPath: home + "/.claude-x"))
}

@Test func ccCopyConfigAndLogin() throws {
    let home = try tempHome()
    let s = CCAccounts(home: home)
    let def = home + "/.claude"
    try write(def + "/settings.json", #"{"model":"opus"}"#)
    try write(def + "/CLAUDE.md", "记忆")
    try write(def + "/skills/a/SKILL.md", "技能")
    try write(def + "/.credentials.json", "秘密")
    try write(def + "/history.jsonl", "历史")
    try write(home + "/.claude.json", #"{"oauthAccount":{"emailAddress":"a@example.com"}}"#)
    try FileManager.default.createSymbolicLink(atPath: def + "/keybindings.json", withDestinationPath: def + "/CLAUDE.md")
    try FileManager.default.createSymbolicLink(atPath: def + "/skills/evil", withDestinationPath: "/etc")
    let target = home + "/.claude-caibao"
    try write(target + "/CLAUDE.md", "自己的")
    let r = try s.add(name: "caibao", dir: "", note: "", copyFrom: "default")
    #expect(r.copied == ["settings.json", "skills"])
    #expect(try String(contentsOfFile: target + "/CLAUDE.md", encoding: .utf8) == "自己的")
    #expect(try String(contentsOfFile: target + "/skills/a/SKILL.md", encoding: .utf8) == "技能")
    for p in [".credentials.json", "history.jsonl", ".claude.json", "keybindings.json", "skills/evil"] {
        #expect((try? FileManager.default.attributesOfItem(atPath: target + "/" + p)) == nil, "不该复制 \(p)")
    }
    #expect(perm(target + "/settings.json") & 0o077 == 0)
    #expect(s.loginEmail(.defaultAccount) == "a@example.com" && s.loginEmail(r.account) == nil)
    let r2 = try s.add(name: "c2", dir: "", note: "", copyFrom: "caibao")
    #expect(r2.copied == ["settings.json", "CLAUDE.md", "skills"])
}

@Test func ccRemoveNoteAndCommands() throws {
    let home = try tempHome()
    let s = CCAccounts(home: home)
    let r = try s.add(name: "Caibao", dir: "", note: "", copyFrom: nil)
    try s.setNote("caibao", "新备注")
    #expect(try s.load().accounts[0].note == "新备注")
    #expect(throws: CCAccountsError.self) { try s.setNote("default", "x") }
    #expect(throws: CCAccountsError.self) { _ = try s.remove("default") }
    #expect(throws: CCAccountsError.self) { _ = try s.remove("nobody") }
    #expect(try s.remove("CAIBAO").dir == r.account.dir)
    #expect(FileManager.default.fileExists(atPath: r.account.dir), "删除账号不删数据目录")
    #expect(try s.load().accounts.isEmpty)

    let a = CCAccount(name: "Work", dir: "/tmp/it's here")
    #expect(CCAccounts.launchCommand(a) == #"CLAUDE_CONFIG_DIR='/tmp/it'\''s here' claude"#)
    #expect(CCAccounts.launchCommand(.defaultAccount) == "claude" && CCAccounts.aliasLine(.defaultAccount) == nil)
    #expect(CCAccounts.aliasLine(CCAccount(name: "Work", dir: "/Users/u/.claude-work")) == #"alias claude-work="CLAUDE_CONFIG_DIR='/Users/u/.claude-work' claude""#)
    #expect(CCAccounts.aliasLine(a)!.hasPrefix("alias claude-work='"))
    #expect(CCAccounts.launchCommand(.defaultAccount, command: "other-tool run claude") == "other-tool run claude")
    #expect(CCAccounts.launchCommand(CCAccount(name: "c", dir: "/d"), command: "caibaoai run") == "CLAUDE_CONFIG_DIR='/d' caibaoai run")
    #expect(CCAccounts.aliasLine(CCAccount(name: "c", dir: "/d"), command: "caibaoai run") == #"alias claude-c="CLAUDE_CONFIG_DIR='/d' caibaoai run""#)
    #expect(CCAccounts.aliasLine(CCAccount(name: "c", dir: "/d"), command: "x 'b'")?.hasPrefix("alias claude-c='") == true)
    #expect(CCAccounts.runCommand(a, "caibaoai run") == "abroad cc-account run Work -- caibaoai run")
}

/// 运行的命令：默认账号存在文件顶层；留空或 claude 恢复默认。
@Test func ccSetCommand() throws {
    let s = CCAccounts(home: try tempHome())
    let r = try s.add(name: "caibao", dir: "", note: "", copyFrom: nil)
    try s.setCommand("CAIBAO", "  caibaoai run ")
    try s.setCommand("default", "claude --continue")
    var f = try s.load()
    #expect(f.accounts[0].command == "caibaoai run" && f.defaultCommand == "claude --continue")
    try s.setCommand("caibao", "claude")
    try s.setCommand("default", "")
    f = try s.load()
    #expect(f.accounts[0].command == nil && f.defaultCommand == nil && s.command(r.account, in: f) == "claude")
    #expect(throws: CCAccountsError.self) { try s.setCommand("nobody", "x") }
    // 改备注、删账号不丢命令。
    try s.setCommand("caibao", "caibaoai run")
    try s.setNote("caibao", "备注")
    #expect(try s.load().accounts[0].command == "caibaoai run")
}

/// 真的用 /bin/sh 跑生成的脚本：SHELL 换成一个把收到的参数和 CLAUDE_CONFIG_DIR 记下来的假 shell。
private func runScript(_ script: String, env: [String: String]) throws -> (Int32, String, String) {
    let dir = try tempHome()
    let rec = dir + "/rec.txt"
    let fake = dir + "/fakeshell"
    try write(fake, "#!/bin/sh\n{ printf 'args:%s|' \"$@\"; printf 'dir:%s|pwd:%s\\n' \"${CLAUDE_CONFIG_DIR-<unset>}\" \"$PWD\"; } >> " + CCAccounts.shellQuote(rec) + "\n")
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: fake)
    let s = CCAccounts(home: dir, launchDir: dir + "/launch")
    let url = try s.writeTerminalScript(script, name: "t")
    #expect(perm(url.path) == 0o700 && perm(dir + "/launch") == 0o700)
    let p = Process()
    p.executableURL = URL(fileURLWithPath: "/bin/sh")
    p.arguments = [url.path]
    p.environment = ["PATH": "/usr/bin:/bin", "HOME": dir, "SHELL": fake, "CLAUDE_CONFIG_DIR": "/elsewhere"].merging(env) { $1 }
    let out = Pipe()
    p.standardOutput = out
    try p.run()
    p.waitUntilExit()
    #expect(!FileManager.default.fileExists(atPath: url.path), "脚本运行后删掉自己")
    let o = String(decoding: out.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    return (p.terminationStatus, (try? String(contentsOfFile: rec, encoding: .utf8)) ?? "", o)
}

@Test func ccTerminalScript() throws {
    let a = CCAccount(name: "caibao", dir: "/tmp/it's dir")
    let (rc, rec, out) = try runScript(CCAccounts.terminalScript(a, configDir: a.dir, command: "caibaoai run --x 'y z'"), env: [:])
    #expect(rc == 0)
    let lines = rec.split(separator: "\n").map(String.init)
    #expect(lines.count == 2)
    #expect(lines.first?.hasPrefix("args:-ic|args:caibaoai run --x 'y z'|dir:/tmp/it's dir|pwd:") == true, "\(lines)")
    #expect(lines.last?.hasPrefix("args:-i|dir:/tmp/it's dir|") == true, "\(lines)")
    #expect(out.contains("Claude Code 账号 caibao") && out.contains("运行：caibaoai run"))

    // 默认账号：去掉 CLAUDE_CONFIG_DIR；只打开 shell 时不运行命令。
    let (rc2, rec2, out2) = try runScript(CCAccounts.terminalScript(.defaultAccount, configDir: "/h/.claude", command: nil), env: [:])
    #expect(rc2 == 0 && rec2.hasPrefix("args:-i|dir:<unset>|") && !rec2.contains("-ic") && out2.contains("cd 到项目目录"))

    // 环境里有会盖过登录的变量：停下，不运行，不打印值。
    let (rc3, rec3, out3) = try runScript(CCAccounts.terminalScript(a, configDir: a.dir, command: "claude"), env: ["ANTHROPIC_API_KEY": "sk-secret"])
    #expect(rc3 == 1 && rec3.isEmpty && out3.contains("ANTHROPIC_API_KEY") && !out3.contains("sk-secret"))
}

/// 旧脚本（10 分钟前没运行掉的）在写新的时清掉。
@Test func ccTerminalScriptCleanup() throws {
    let dir = try tempHome()
    let s = CCAccounts(home: dir, launchDir: dir + "/launch")
    let old = try s.writeTerminalScript("x", name: "a", now: Date())
    try FileManager.default.setAttributes([.modificationDate: Date(timeIntervalSinceNow: -3600)], ofItemAtPath: old.path)
    let fresh = try s.writeTerminalScript("x", name: "b")
    _ = try s.writeTerminalScript("x", name: "c")
    #expect(!FileManager.default.fileExists(atPath: old.path) && FileManager.default.fileExists(atPath: fresh.path))
}

private func ccStatus(enabled: Bool, testMode: Bool, managed: Bool = false, launchControl: Bool = true) -> String {
    var j = statusJSON(state: "RESTORED", gate: false)
    j.removeLast()
    return j + ",\"launch_control\":\(launchControl),\"claude_code\":{\"enabled\":\(enabled),\"managed\":\(managed),\"test_mode\":\(testMode),\"listening\":\(enabled),\"effective\":false}}"
}

/// 主窗口账号页上第四道（caibao 兜底）的开关：现状来自状态接口；测试模式不算“盖过各账号的代理变量”；
/// 拨动走敏感操作（没有提权会话时给终端命令），和现状相同或没有开关时什么也不做。
@MainActor
@Test func ccFallbackSwitch() async throws {
    let home = try tempHome()
    let st = Box(ccStatus(enabled: false, testMode: true))
    let t = FakeTransport { req in req.path == "/v1/status" ? json(200, st.v) : json(404, "{}") }
    let m = CCAccountsModel(client: APIClient(transport: t), store: CCAccounts(home: home))
    await m.load()
    #expect(m.claudeProxy?.switchShown == true && m.claudeProxy?.enabled == false && m.claudeProxy?.testMode == true)
    #expect(m.claudeProxy?.text == L10n.claudeCodeOff && !m.proxyOverrides)
    await m.setClaudeProxy(false)
    #expect(m.terminal == nil, "和现状相同：不动")
    await m.setClaudeProxy(true)
    #expect(m.terminal?.commands == [SensitiveOperation.claudeProxy(on: true).terminalCommand])

    st.v = ccStatus(enabled: true, testMode: true)
    await m.load()
    #expect(m.claudeProxy?.enabled == true && !m.proxyOverrides, "测试模式不写托管设置")
    st.v = ccStatus(enabled: true, testMode: false)
    await m.load()
    #expect(m.claudeProxy?.text == L10n.claudeCodeListenOnly && !m.proxyOverrides, "只监听：按账号选，不盖过")
    st.v = ccStatus(enabled: true, testMode: false, managed: true)
    await m.load()
    #expect(m.proxyOverrides && m.claudeProxy?.managed == true)

    st.v = ccStatus(enabled: false, testMode: false, launchControl: false)
    await m.load()
    #expect(m.claudeProxy?.switchShown == false)
    let before = m.terminal
    await m.setClaudeProxy(true)
    #expect(m.terminal == before, "没有开关时不动")
}

/// 页面模型：列出（默认在前、登录状态）、添加（错误留在表单里）、删除、第四道开着时的提示。
@MainActor
@Test func ccAccountsModel() async throws {
    let home = try tempHome()
    try write(home + "/.claude.json", #"{"oauthAccount":{"emailAddress":"me@example.com"}}"#)
    let proxyOn = Box(true)
    let t = FakeTransport { req in
        if req.path == "/v1/status" { return json(200, ccStatus(enabled: proxyOn.v, testMode: false, managed: proxyOn.v)) }
        return json(404, "{}")
    }
    let opened = Box<[URL]>([])
    let failOpen = Box(false)
    let m = CCAccountsModel(client: APIClient(transport: t), store: CCAccounts(home: home, launchDir: home + "/launch"),
                            openTerminal: { url in opened.v.append(url); return failOpen.v ? "不让开" : nil })
    await m.load()
    #expect(m.state == .loaded && m.rows.count == 1 && m.rows[0].account.isDefault && m.rows[0].email == "me@example.com" && m.proxyOverrides)

    m.startAdd()
    #expect(m.adding && m.formCopyFrom == "default")
    // 数据目录的默认值（按 Tab 填入的）：名字合规才有。
    #expect(m.formDirSuggestion == nil && m.formDirPlaceholder == "~/.claude-<名字>")
    m.formName = "bad name"
    #expect(m.formDirSuggestion == nil)
    m.formName = " caibao "
    #expect(m.formDirSuggestion == home + "/.claude-caibao" && m.formDirPlaceholder == home + "/.claude-caibao")
    m.formName = "bad name"
    #expect(!m.submitAdd() && m.adding && (m.formError ?? "").contains("名字只能是"))
    m.formName = "caibao"
    m.formNote = "经 caibao 用"
    m.formCopyFrom = ""
    #expect(m.submitAdd() && !m.adding && m.formError == nil)
    #expect(m.rows.map(\.account.name) == ["default", "caibao"] && m.rows[1].email == nil)
    #expect(m.rows[1].launch.hasPrefix("CLAUDE_CONFIG_DIR=") && (m.info ?? "").contains("已添加账号 caibao"))

    m.startNote(m.rows[1].account)
    m.noteDraft = "改了"
    m.saveNote()
    #expect(m.rows[1].account.note == "改了" && m.editingNote == nil)

    m.startCommand(m.rows[1].account)
    #expect(m.commandDraft == "claude")
    m.commandDraft = "caibaoai run"
    m.saveCommand()
    #expect(m.rows[1].command == "caibaoai run" && m.editingCommand == nil)
    #expect(m.rows[1].launch.hasSuffix("' caibaoai run") && m.rows[1].wrap == "abroad cc-account run caibao -- caibaoai run")
    #expect(m.rows[1].alias?.hasSuffix(" caibaoai run\"") == true)
    await m.openInTerminal(m.rows[1], run: true)
    let script = try String(contentsOf: opened.v[0], encoding: .utf8)
    #expect(script.contains("cmd='caibaoai run'") && script.contains("export CLAUDE_CONFIG_DIR=") && m.notice == nil)
    failOpen.v = true
    await m.openInTerminal(m.rows[1], run: false)
    #expect(!FileManager.default.fileExists(atPath: opened.v[1].path), "打不开时删掉脚本")
    #expect(m.notice?.text.raw.contains("不让开") == true)

    m.removing = m.rows[1].account
    m.confirmRemove()
    #expect(m.rows.count == 1 && m.removing == nil && (m.info ?? "").contains("还在"))

    proxyOn.v = false
    await m.load()
    #expect(!m.proxyOverrides)
}

/// v0.75：账号的“经第四道联网”——改这个账号自己的 settings.json 的 env：别的键原样保留，原有的代理变量记下、关掉时还原；
/// 关掉时被用户改过的变量不动；符号链接、坏 JSON 拒绝。
@MainActor
@Test func ccViaFallback() async throws {
    let home = try tempHome()
    let s = CCAccounts(home: home)
    _ = try s.add(name: "caibao", dir: "", note: "", copyFrom: nil)
    let a = try #require(s.find(try s.load(), "caibao"))
    let path = s.settingsPath(a)
    try write(path, #"{"model":"opus","env":{"HTTPS_PROXY":"http://127.0.0.1:7890","FOO":"1"}}"#)
    #expect(!s.viaFallback(a))
    try s.setViaFallback("caibao", true)
    #expect(s.viaFallback(a))
    func env() throws -> [String: Any] {
        let o = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: path))) as! [String: Any]
        #expect(o["model"] as? String == "opus")
        return o["env"] as? [String: Any] ?? [:]
    }
    var e = try env()
    #expect(e["FOO"] as? String == "1" && e["https_proxy"] as? String == CCAccounts.fallbackProxyURL
            && e["NO_PROXY"] as? String == CCAccounts.fallbackNoProxy && e.count == 7)
    #expect(try s.load().proxyBackups?["caibao"] == ["HTTPS_PROXY": "http://127.0.0.1:7890"])
    try s.setViaFallback("caibao", true) // 再打开一次：备份不被我们的值覆盖
    #expect(try s.load().proxyBackups?["caibao"] == ["HTTPS_PROXY": "http://127.0.0.1:7890"])
    try s.setViaFallback("caibao", false)
    e = try env()
    #expect(!s.viaFallback(a) && e.count == 2 && e["HTTPS_PROXY"] as? String == "http://127.0.0.1:7890" && e["FOO"] as? String == "1")
    #expect(try s.load().proxyBackups == nil)

    // 没有 settings.json：打开时新建、关掉后去掉 env；用户改过的变量关掉时不动
    let b = try s.add(name: "b", dir: "", note: "", copyFrom: nil).account
    try s.setViaFallback("b", true)
    #expect(s.viaFallback(b))
    var o = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: s.settingsPath(b)))) as! [String: Any]
    var be = o["env"] as! [String: Any]
    be["http_proxy"] = "http://mine:1"
    o["env"] = be
    try write(s.settingsPath(b), String(decoding: try JSONSerialization.data(withJSONObject: o), as: UTF8.self))
    try s.setViaFallback("b", false)
    o = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: s.settingsPath(b)))) as! [String: Any]
    #expect((o["env"] as? [String: Any])?.count == 1 && (o["env"] as? [String: Any])?["http_proxy"] as? String == "http://mine:1")

    // 坏 JSON、符号链接：拒绝、不改
    try write(path, "{bad")
    #expect(throws: CCAccountsError.self) { try s.setViaFallback("caibao", true) }
    try FileManager.default.removeItem(atPath: path)
    try FileManager.default.createSymbolicLink(atPath: path, withDestinationPath: home + "/elsewhere.json")
    #expect(throws: CCAccountsError.self) { try s.setViaFallback("caibao", true) }
}

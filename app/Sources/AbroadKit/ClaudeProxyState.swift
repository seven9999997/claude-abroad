// 第四道（Claude Code 的本机代理，v0.68 的开关）的状态文字：设置窗口和主窗口“Claude Code 账号”页共用。
import AbroadAPI
import Foundation

public struct ClaudeProxyState: Sendable {
    public var launchControlOn: Bool
    public var claudeCode: DaemonClaudeProxyStatus?

    public init(launchControlOn: Bool, claudeCode: DaemonClaudeProxyStatus?) {
        self.launchControlOn = launchControlOn
        self.claudeCode = claudeCode
    }

    /// 开着没有。
    public var enabled: Bool { claudeCode?.enabled ?? false }
    /// 测试模式（开发安装：只能只监听，不写托管设置）。
    public var testMode: Bool { claudeCode?.testMode ?? false }
    /// v0.75：打开着且写了托管设置（管本机所有 Claude Code）；假时只监听，按账号选。
    public var managed: Bool { enabled && (claudeCode?.managed ?? false) }

    /// 第四层的状态文字：未开启（默认关）、测试模式、生效、未写入、未生效（托管设置的问题或端口没在听）、有冲突；
    /// 打开着时总带覆盖范围那句。没打开启动管控时“未启用”（没有开关）。
    public var text: String {
        if !launchControlOn { return L10n.launchControlOff }
        guard let c = claudeCode else { return L10n.claudeCodeUnknown }
        if !c.enabled {
            return c.leftover == true ? L10n.claudeCodeOff + "\n" + L10n.claudeCodeLeftover : L10n.claudeCodeOff
        }
        if c.testMode == true {
            return L10n.claudeCodeTestMode + (c.listening ? "" : "\n" + L10n.claudeCodePortDown)
        }
        if c.managed != true {
            return L10n.claudeCodeListenOnly + (c.listening ? "" : "\n" + L10n.claudeCodePortDown)
        }
        var parts: [String] = []
        let s = c.settings
        if s == nil || s?.written == false {
            parts.append(L10n.claudeCodeNotWritten)
        } else if c.effective {
            parts.append(L10n.claudeCodeEffective)
        } else {
            var why: [String] = []
            if let p = s?.problem, !p.isEmpty { why.append(L10n.claudeCodeProblem(p)) }
            if !c.listening { why.append(L10n.claudeCodePortDown) }
            parts.append(L10n.claudeCodeNotEffective + (why.isEmpty ? "" : "：" + why.joined(separator: "；")))
        }
        if let cs = s?.conflicts, !cs.isEmpty {
            parts.append(L10n.claudeCodeConflicts(cs.map { $0.var.isEmpty ? $0.file + "：" + L10n.claudeCodeUnparsable : $0.file + "：" + $0.var }))
        }
        parts.append(L10n.claudeCodeScope)
        return parts.joined(separator: "\n")
    }

    /// 第四层是否有问题（界面标成警告色）。打开着：写入过但未生效、端口没在听、有冲突；关着：只有留下的文件。
    public var warn: Bool {
        guard let c = claudeCode else { return false }
        if !c.enabled { return c.leftover == true }
        if c.testMode == true || c.managed != true { return !c.listening }
        let written = c.settings?.written ?? false
        return (written && !c.effective) || !c.listening || !(c.settings?.conflicts ?? []).isEmpty
    }

    /// 第四道的开关在这次安装里有没有（打开了启动管控、后台报告了第四层）：没有时界面不显示后果和命令。
    public var switchShown: Bool { launchControlOn && claudeCode != nil }
}

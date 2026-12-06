// caibao 线路（设计 10.5 v0.77；v0.78 起第四道就是它）：用户自己部署的 caibao 线路的客户端（代码在本仓库 caibao/）。
// 本机装 caibao 命令和常驻的本地 Agent（127.0.0.1:7891），Agent 经 TLS 隧道连到用户 VPS 上的 relay，由 VPS 去连 Anthropic。
// 账号上的“经 caibao 联网”把这个账号 settings.json 的代理指向 Agent（CCAccounts.setViaCaibao）；Claude 看到的是 VPS 的出口（用户认可）。
//
// 这里只做三件事：看装没装、Agent 在不在；校验用户填的连接信息；生成在终端里运行的安装脚本。
// - 程序从用户自己的 VPS 下载（<下载地址>/install.sh，安装脚本按 SHA256SUMS 校验程序），caibao 的程序不打进应用（代码在本仓库 caibao/，服务端由用户自己部署）；
// - 不带 --initenv、--dns：不改任何 Claude 的配置（默认账号的 settings.json、/etc/resolver 都不碰）；
// - token 只交给 caibao 的安装脚本，由它存进 caibao 自己的 ~/.claude-proxy/caibao.json；Claude 出国不另存。
//   脚本一运行就先删掉自己，token 不留在文件里，也不进 shell 历史。
import Foundation

/// 安装 caibao 要填的四样（都来自服务端 install-relay.sh 首次运行时打印的内容和 VPS 的下载目录）。
public struct CaibaoInstallForm: Sendable, Equatable {
    /// 下载目录，例如 https://203.0.113.5:8788/dl（结尾的 / 和 /install.sh 会去掉）。
    public var base: String
    /// relay 的地址和端口，例如 203.0.113.5:8444。
    public var relay: String
    public var token: String
    /// relay 证书的 SHA-256 指纹。
    public var fingerprint: String

    public init(base: String = "", relay: String = "", token: String = "", fingerprint: String = "") {
        self.base = base
        self.relay = relay
        self.token = token
        self.fingerprint = fingerprint
    }
}

/// caibao 在本机的状态。
public struct CaibaoStatus: Sendable, Equatable {
    /// ~/.claude-proxy/caibao 存在且可执行。
    public var installed: Bool
    /// 本地 Agent 在 127.0.0.1:7891 上能连上。
    public var agentUp: Bool

    public init(installed: Bool, agentUp: Bool) {
        self.installed = installed
        self.agentUp = agentUp
    }
}

public enum Caibao {
    public static let agentPort: UInt16 = 7891

    public static func installDir(home: String) -> String { (home as NSString).appendingPathComponent(".claude-proxy") }
    public static func binary(home: String) -> String { (installDir(home: home) as NSString).appendingPathComponent("caibao") }

    /// 读本机状态：程序在不在（经 CCAccounts 只读）、Agent 端口连不连得上（只连回环，不发任何数据）。
    public static func status(home: String = NSHomeDirectory(), probe: (UInt16) -> Bool = loopbackListening) -> CaibaoStatus {
        CaibaoStatus(installed: CCAccounts(home: home).isExecutable(binary(home: home)), agentUp: probe(agentPort))
    }

    /// 127.0.0.1:port 上有没有程序在监听（连上就关，回环上没人监听时立即被拒）。
    public static func loopbackListening(_ port: UInt16) -> Bool {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        guard fd >= 0 else { return false }
        defer { close(fd) }
        var addr = sockaddr_in()
        addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_port = port.bigEndian
        addr.sin_addr.s_addr = inet_addr("127.0.0.1")
        let r = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { connect(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
        }
        return r == 0
    }

    private static let relayRe = try! NSRegularExpression(pattern: "^(\\[[0-9A-Fa-f:]+\\]|[A-Za-z0-9.-]+):[0-9]{1,5}$")
    private static let fingerprintRe = try! NSRegularExpression(pattern: "^[0-9A-Fa-f:]{32,128}$")

    private static func matches(_ re: NSRegularExpression, _ s: String) -> Bool {
        re.firstMatch(in: s, range: NSRange(s.startIndex..., in: s)) != nil
    }

    /// 校验并整理表单（去掉首尾空白、下载地址结尾的 / 和 /install.sh）。不对时给一句面向用户的话。
    public static func validate(_ f: CaibaoInstallForm) -> Result<CaibaoInstallForm, CCAccountsError> {
        let action = "安装 caibao"
        let trim = { (s: String) in s.trimmingCharacters(in: .whitespacesAndNewlines) }
        var base = trim(f.base)
        if base.hasSuffix("/install.sh") { base = String(base.dropLast("/install.sh".count)) }
        while base.hasSuffix("/") { base.removeLast() }
        guard base.hasPrefix("https://"), let u = URL(string: base), let host = u.host, !host.isEmpty,
              base.rangeOfCharacter(from: .whitespacesAndNewlines) == nil else {
            return .failure(CCAccountsError(action, "下载地址要是 https:// 开头的网址", "填 VPS 上 caibao 的下载目录，例如 https://<VPS_IP>:8788/dl"))
        }
        let relay = trim(f.relay)
        guard matches(relayRe, relay), let port = Int(relay.split(separator: ":").last ?? ""), (1...65535).contains(port) else {
            return .failure(CCAccountsError(action, "relay 地址要写成“地址:端口”", "例如 <VPS_IP>:8444"))
        }
        let token = trim(f.token)
        guard !token.isEmpty, token.rangeOfCharacter(from: .whitespacesAndNewlines.union(.controlCharacters)) == nil else {
            return .failure(CCAccountsError(action, "token 是空的或带了空白", "照服务端安装时打印的 token 原样粘贴"))
        }
        let fp = trim(f.fingerprint)
        guard matches(fingerprintRe, fp) else {
            return .failure(CCAccountsError(action, "证书指纹只能是十六进制（可以带冒号）", "照服务端安装时打印的指纹原样粘贴"))
        }
        return .success(CaibaoInstallForm(base: base, relay: relay, token: token, fingerprint: fp))
    }

    /// 在终端里运行的安装脚本（表单要先经 validate）。先删掉自己，再下载 caibao 的安装脚本到临时目录运行，
    /// 不带 --initenv、--dns；结束后停住等回车，方便看输出。
    public static func installScript(_ f: CaibaoInstallForm) -> String {
        let q = CCAccounts.shellQuote
        return [
            "#!/bin/zsh",
            "rm -f -- \"$0\" # 脚本里有 token：一运行就删掉自己",
            "printf '%s\\n' " + q("安装 caibao 线路：从 " + f.base + " 下载，不带 --initenv、--dns（不改 Claude 的配置）"),
            "tmp=$(mktemp -d) || exit 1",
            "trap 'rm -rf \"$tmp\"' EXIT",
            "if curl -fsSL --proto '=https' " + q(f.base + "/install.sh") + " -o \"$tmp/install.sh\" && sh \"$tmp/install.sh\" --relay "
                + q(f.relay) + " --token " + q(f.token) + " --fingerprint " + q(f.fingerprint) + "; then",
            "  printf '\\n%s\\n' " + q(L10n.cbInstallDoneTerminal),
            "else",
            "  printf '\\n%s\\n' " + q(L10n.cbInstallFailedTerminal),
            "fi",
            "printf '%s' " + q(L10n.cbPressReturn),
            "read -r _",
        ].joined(separator: "\n") + "\n"
    }
}

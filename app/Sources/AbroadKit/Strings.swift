// 界面文字集中在这里（m5-plan v2.5 决定 6）：视图和视图模型只引用 L10n，不在各处写字面文字，便于以后加别的语言。
import AbroadAPI
import Foundation

public enum L10n {
    public static let appName = "Claude 出国"

    // 五种状态
    public static let phaseAbroad = "已出国"
    public static let phaseOffline = "断网"
    public static let phaseHome = "已回国"
    public static let phaseChecking = "检查中"
    public static let phaseError = "出错"

    // 菜单和按钮
    public static let enable = "启用"
    public static let disable = "停用"
    public static let restore = "一键回国"
    public static let openWindow = "打开主窗口…"
    public static let quit = "退出 Claude 出国"
    public static let confirm = "确认"
    public static let cancel = "取消"
    public static let copyCommand = "拷贝命令"
    public static let close = "关闭"

    // 首页
    public static let homeTitle = "首页"
    public static let mainExit = "主代理出口"
    public static let mainExitNone = "还没有：应用主代理后显示"
    public static let gateReasons = "关闭原因"
    public static let region = "地区"

    // 提示
    public static let backendDown = "后台服务没有运行"
    public static let backendDownDetail = "请确认后台服务已安装并在运行；恢复后这里会自动更新。"
    public static let backendNoListener = "后台服务没有在监听（可能正在重启）"
    public static let backendRejected = "后台服务拒绝了这个连接（只接受当前登录的用户）"
    public static let busy = "有别的操作在进行，请稍后再试"
    public static let unsupported = "后台服务现在的模式不提供这项功能"
    public static let confirmTitle = "需要确认"
    public static let processesWillQuit = "会强制结束的 Claude 进程"
    public static let processesUnverified = "没能确认、不会结束的进程"
    public static let regionChange = "地区变化"
    public static let terminalTitle = "这一步请在终端执行"
    public static let terminalDetail = "这是需要本人授权的操作。请打开“终端”，执行下面的命令，按提示输入密码并确认："
    public static let interrupted = "上一次操作没有做完：可以再点一次继续，或一键回国"
    public static let protectionLost = "断网保护没有生效，可能有别的软件改了系统的防火墙规则"
    public static let securityNoteTitle = "调用方签名校验未启用"
    public static let securityUnsignedTitle = "这个应用没有 Claude 出国的签名，只能查看"

    // 安装引导
    public static let setupTitle = "安装引导"
    public static let setupWelcome = "欢迎"
    public static let setupService = "后台服务"
    public static let setupMainProxy = "配置主代理"
    public static let setupDone = "完成"
    public static let setupWelcomeText = "Claude 出国让 Claude 的流量只经你选的主代理出去；主代理不可用时断网，而不是走本机网络。接下来三步：确认后台服务在运行、配置主代理、完成。"
    public static let setupServiceText = "后台服务还没有连上。这一版没有开发者签名，不提供正式安装包，后台服务要用开发安装脚本（sudo scripts/m6/install/install.sh）注册，或者手动加载。请在“终端”里执行："
    public static let setupServiceOK = "后台服务已经连上。"
    public static let setupServiceCommand = "sudo launchctl bootstrap system /Library/LaunchDaemons/com.claude-abroad.abroadd.plist"
    public static let setupTemporary = "这是临时做法"
    public static let setupMainProxyText = "添加来源、选择节点并“应用主代理”。应用成功后才能完成引导。"
    public static let setupMainProxyDone = "主代理已经应用。"
    public static let setupDoneText = "设置完成。之后可以在菜单栏里启用、停用和一键回国。"
    public static let next = "下一步"
    public static let finish = "完成"
    public static let recheck = "重新检查"
    public static let openMainProxy = "打开主代理页面"

    // 主代理页面
    public static let mainProxyTitle = "主代理"
    public static let sources = "来源"
    public static let noSources = "还没有来源"
    public static let nodes = "节点"
    public static let addSource = "添加来源"
    public static let addSubscription = "订阅地址"
    public static let addLocalFile = "本地配置文件"
    public static let addManualNode = "手动节点"
    public static let sourceName = "名字"
    public static let subscriptionURL = "订阅地址"
    public static let chooseFile = "选择文件…"
    public static let dropFileHint = "或把配置文件拖到这里"
    public static let nodeTypeLabel = "类型"
    public static let nodeServer = "服务器"
    public static let nodePort = "端口"
    public static let nodeUser = "用户名（可不填）"
    public static let nodePassword = "密码（可不填）"
    public static let viaHostToggle = "经本机网络抓取订阅"
    public static let viaHostExplain = "现在没有启用，没有主代理可走。要抓取订阅，只能经本机网络直接连订阅地址（订阅服务方会看到你本机的地址）。确定的话勾选“经本机网络抓取订阅”，请重新填写地址后再提交（刚才的地址提交时已经清掉）；或者先启用再更新。"
    public static let submit = "添加"
    public static let delete = "删除"
    public static let refreshSource = "更新订阅"
    public static let refreshViaHost = "经本机网络更新"
    public static let needsReselect = "订阅更新后选中的节点不在了：请重新选择（正在运行的主代理不受影响）"
    public static let exitNode = "出口节点"
    public static let relays = "中转（按顺序）"
    public static let addRelay = "加一跳中转"
    public static let removeRelay = "去掉"
    public static let none = "（未选）"
    public static let applyMain = "应用主代理"
    public static let applying = "正在应用：切换、下发、检查…"
    public static let applySaved = "已保存选择"
    public static func applySucceeded(_ country: String, _ tz: String) -> String { "主代理已应用：出口在 \(country)" + (tz.isEmpty ? "" : "（\(tz)）") }
    public static let rollbackDone = "已经回到原来的主代理"
    public static let rollbackIncomplete = "恢复原来的主代理没有完成，稍后会自动重试"
    public static let checkMain = "检查主代理"
    public static let checking = "正在检查…"
    public static func checkOK(_ country: String, _ tz: String, _ rule: String) -> String { "主代理可用：出口在 \(country)" + (tz.isEmpty ? "" : "（\(tz)）") + "，规则 \(rule)" }
    public static let lanTitle = "确认局域网节点"
    public static func lanText(_ name: String) -> String { "节点“\(name)”在你的局域网里，确认后虚拟机可以连到这个地址。" }
    public static let addBadURL = "订阅地址要以 http:// 或 https:// 开头"
    public static let addNoFile = "请先选择一个配置文件"
    public static let addReadFailed = "读不了这个文件"
    public static let addBadNode = "请粘贴代理（每行一个），例如 1.2.3.4:1080:用户名:密码 或 socks5://… 、ss://… 这样的链接"
    public static let nodeLinesLabel = "代理"
    public static let nodeLinesPlaceholder = "粘贴代理，每行一个"
    public static let nodeLinesHelp = "支持：服务器:端口:用户名:密码（按 SOCKS5）、服务器:端口、socks5://用户名:密码@服务器:端口、http://…、https://…，以及 ss://、vmess://、vless://、trojan://、hysteria2://、tuic:// 分享链接。链接里 # 后面是节点名；名字不填时整组叫“手动节点”。"
    public static let tempFileFailed = "没能写临时文件"
    public static let defaultSubscriptionName = "订阅"
    public static let defaultNodeName = "手动节点"
    public static let terminalTempFile = "要提交的内容已经存进一个只有你能读的临时文件（关闭这个提示时会删除）："
    public static let terminalStepWrite = "第一步：内容已存进临时文件"
    public static let terminalStepRun = "第二步：在“终端”里执行"
    public static let terminalDone = "执行完了"
    public static let homeTab = "首页"

    // 其余页面（M5-9）
    public static let loadFailed = "加载失败"
    public static let laterVersion = "在以后的版本提供"
    public static let exitsTitle = "分流出口"
    public static let noExits = "没有分流出口：所有流量走主代理"
    public static let exitTag = "标签"
    public static let exitKind = "类型"
    public static let exitAdd = "导入出口"
    public static let exitCheck = "检查"
    public static let exitUp = "可用"
    public static let exitDown = "不可用"
    public static let exitFormIncomplete = "请填写标签并选择配置文件"
    public static func exitConns(_ tcp: Int64, _ udp: Int64) -> String { "连接 TCP \(tcp) · UDP \(udp)" }
    public static let appsTitle = "应用分流"
    // 补齐一：规则里的四项（说明文字集中在这里）。
    public static let rulesListsTitle = "域名与其他规则"
    public static let rulesLocalTitle = "本地域名名单"
    public static let rulesLocalHelp = "名单里的域名走本机网络，不经代理（公司内网、局域网设备的域名）。添加是放松保护，需要本人授权；Claude 的域名加不进来。"
    public static let rulesPinnedTitle = "置顶域名"
    public static let rulesPinnedHelp = "置顶域名永远走主代理，不管哪个应用发起。内置的几个删不掉；你追加的可以删（删除是放松保护，需要本人授权）。追加的置顶域名不进 Claude 域名解析锁。"
    public static let rulesPinnedBuiltin = "内置（删不掉，含各自的子域名）"
    public static let rulesNoFakeTitle = "不分配假地址的名单"
    public static let rulesNoFakeHelp = "名单里的域名经主代理的加密 DNS 解析出真实地址，之后的连接仍按规则走（默认走主代理）；适合投屏、设备发现一类需要真实地址的域名。内置的几项（时间同步、联网检测、.lan、.local）删不掉。添加是放松保护，需要本人授权；Claude 的域名和置顶域名加不进来。"
    public static let allowLANTitle = "允许局域网"
    public static let allowLANHelp = "关掉后，局域网里的打印机、NAS、投屏、别的电脑的共享都连不上（断网和启用时都一样）。关掉是收紧；从关到开是放松保护，需要本人授权。已回国时只记下，下次启用生效。"
    // 补齐四：环境检测的历史、系统进程单列。
    public static let envHistoryTitle = "历史"
    public static let envHistoryEmpty = "还没有环境检测的历史（启用之后每一轮检测都会记下；结果和上一条相同时只更新时间）"
    public static let envHistoryClear = "清空历史"
    public static func envHistoryLine(_ at: String, _ hard: String, _ until: String?) -> String {
        at + "  硬性项：" + hard + (until.map { "（一直到 " + $0 + "）" } ?? "")
    }
    public static func envHistoryChanged(_ items: [String]) -> String { "变了：" + items.joined(separator: "、") }
    public static let appsSystemSection = "系统进程"
    public static let sharedRuleWarnTitle = "这个进程替很多应用联网"
    public static func sharedRuleWarn(_ note: String) -> String { note + "。改它的规则会同时影响那些应用，确定要改吗？" }
    public static let sharedRuleConfirm = "仍然修改"
    public static let rulesOfflineTitle = "离线放行名单"
    public static let rulesOfflineHelp = "停用或闸门关着时仍可直连的应用（应用 ID）。添加是放松保护，需要本人授权；Claude 加不进来。"
    public static let rulesUDP443Title = "拦截 UDP 443"
    public static let rulesUDP443Help = "打开后拦下 QUIC，浏览器改用 TCP，域名识别更可靠。关掉是放松保护，需要本人授权。"
    public static let rulesAddPlaceholder = "添加"
    public static let rulesNoChange = "没有改动（已经是这样）"
    public static let rulesBuiltinReadonly = "这是内置的置顶域名，删不掉（只能删你追加的）"
    public static let rulesChangedReloaded = "规则刚被别处改过，已刷新，请再确认一次"
    public static let liveApps = "在联网的应用"
    public static let ruleList = "规则"
    public static let actionDirect = "本机网络"
    public static let actionBlock = "阻止"
    public static let actionMain = "主代理"
    public static let actionDefault = "（默认）"
    public static let dropAffected = "断开受影响的连接"
    public static let dropAppHint = "把应用拖到这里添加规则"
    public static let directClaudeDomains = "设成“本机网络”的应用访问 Claude 的域名时仍走主代理（置顶域名，防止从本机地址访问 Claude）。"
    public static let claudeNoDirect = "Claude 的应用不能设成“本机网络”（会从本机地址访问 Claude）。"
    public static let proxyNoDirect = "代理软件不能设成“本机网络”（它转发的别的应用的流量会从本机地址出去）。"
    public static let authorizationReason = "这个改动放松了保护，需要本人授权"
    public static let envTitle = "环境检测"
    public static let envHard = "硬性项"
    public static let envWarn = "警告项"
    public static let envRerun = "立即重新检测"
    public static let envDevice = "设备体检"
    // Claude Code 多账号（设计 10.5，v0.74）。
    // 各页面顶部的总览卡片（2026-12-02 改版）。
    public static let mpHeroNone = "还没有主代理"
    public static let mpHeroNoneDetail = "先在下面添加节点来源，再选出口节点应用"
    public static let mpHeroApplied = "已应用"
    public static let mpHeroSaved = "已保存，启用后生效"
    public static func mpHeroRelays(_ n: Int) -> String { n == 0 ? "直连出口节点" : "经 \(n) 个中转" }
    public static let mpStatSources = "节点来源"
    public static let mpStatNodes = "可选节点"
    public static let mpStatRelays = "中转"
    public static let mpStatUDP = "UDP"
    public static let exHeroNone = "还没有分流出口"
    public static let exHeroNoneDetail = "导入 WireGuard 等配置后，可以让指定的应用走这个出口"
    public static func exHeroAllUp(_ n: Int) -> String { "\(n) 个分流出口都可用" }
    public static func exHeroSomeDown(_ down: Int, _ total: Int) -> String { "\(total) 个分流出口里 \(down) 个不可用" }
    public static let exHeroUpDetail = "按应用分流的连接从这里出去；连接数实时统计"
    public static let exHeroDownDetail = "指向不可用出口的规则会回退到主代理，见下面各出口的说明"
    public static let exStatUp = "可用"
    public static let exStatDown = "不可用"
    public static let exStatTCP = "TCP 连接"
    public static let exStatUDP = "UDP 连接"
    public static func apHeroTitle(_ n: Int) -> String { "\(n) 个应用正在联网" }
    public static let apHeroNone = "现在没有应用在联网"
    public static func apHeroDetail(_ rules: Int) -> String { rules == 0 ? "还没有按应用的规则：都走默认去向" : "\(rules) 个应用设了去向，其余走默认" }
    public static let apStatApps = "应用"
    public static let apStatSystem = "系统进程"
    public static let apStatRules = "已设去向"
    public static let apStatConns = "连接"
    public static let rgHeroDetailManual = "手动指定的地区"
    public static let rgHeroDetailExit = "跟随主代理出口的地区"
    public static func rgHeroPending(_ n: Int) -> String { "\(n) 项等待还原" }
    public static let rgStatTimezone = "时区"
    public static let rgStatLang = "语言"
    public static let rgStatLocale = "地区格式"
    public static let rgStatPending = "待还原"
    public static func egHeroTitle(_ phase: String) -> String { "虚拟机：" + phase }
    public static let egStatEngines = "引擎在运行"
    public static let egStatUptime = "运行时间"
    public static let egStatRestarts = "重新启动"
    public static let egStatFailures = "失败"
    public static func ccHeroTitle(_ n: Int) -> String { "\(n) 个 Claude Code 账号" }
    public static let ccStatAccounts = "账号"
    public static let ccStatLoggedIn = "已登录"
    public static let ccStatNotLoggedIn = "还没登录"
    public static let ccStatViaCaibao = "经 caibao"
    /// 时长：3 天 2 小时、2 小时 5 分、5 分钟、30 秒。
    public static func duration(_ s: Int64) -> String {
        if s >= 86400 { return "\(s / 86400) 天 \((s % 86400) / 3600) 小时" }
        if s >= 3600 { return "\(s / 3600) 小时 \((s % 3600) / 60) 分" }
        if s >= 60 { return "\(s / 60) 分钟" }
        return "\(s) 秒"
    }
    public static let ccTitle = "Claude Code 账号"
    public static let ccIntro = "每个账号一个数据目录（CLAUDE_CONFIG_DIR），登录、settings、历史各自独立，可以同时运行。这里只管目录和启动命令，不碰登录凭证。"
    public static let ccDefaultBadge = "默认"
    public static let ccDefaultNote = "不设 CLAUDE_CONFIG_DIR 时用的就是它（~/.claude 和 ~/.claude.json）"
    public static func ccLoggedIn(_ email: String) -> String { "已登录：" + email }
    public static let ccNotLoggedIn = "还没登录"
    public static let ccLoginHint = "还没登录：点“在终端中打开”，在 Claude Code 里执行 /login。"
    public static let ccCLIUsage = "命令行用法"
    public static let ccDataDir = "数据目录"
    public static let ccLaunch = "启动"
    public static let ccAlias = "别名（加进 ~/.zshrc）"
    public static let ccWrap = "套在别的工具前面"
    public static let ccAdd = "添加账号"
    public static let ccAddTitle = "添加 Claude Code 账号"
    public static let ccName = "名字"
    public static let ccNamePlaceholder = "例如 caibao"
    public static let ccNameHelp = "1–32 个字母、数字、- 或 _；用在别名和命令里"
    public static let ccNote = "备注"
    public static let ccNotePlaceholder = "例如 经 caibao 用"
    public static let ccDir = "数据目录"
    public static let ccDirHelp = "留空就用默认的（空着时按 Tab 填入）；可以选别的位置。已存在的目录必须是你自己的、不能是符号链接"
    public static let ccChooseDir = "选择…"
    public static let ccCopyFrom = "复制配置"
    public static let ccCopyNone = "不复制，从空白开始"
    public static func ccCopyFromAccount(_ name: String) -> String { "从 " + name + " 复制" }
    public static let ccCopyHelp = "只复制 settings.json、CLAUDE.md、keybindings.json、agents、commands、skills、output-styles；不复制登录、历史和 .claude.json。之后各账号的 settings 各自独立。"
    public static let ccCreate = "添加"
    public static let ccCancel = "取消"
    public static let ccEditNote = "改备注"
    public static let ccSave = "保存"
    public static let ccRemove = "删除"
    public static func ccRemoveTitle(_ name: String) -> String { "删除账号 " + name + "？" }
    public static func ccRemoveDetail(_ dir: String) -> String { "只删记录，数据目录 " + dir + " 不会删（里面有登录和历史）。不要了可以自己在访达里删除。" }
    public static func ccAdded(_ name: String, _ dir: String, _ copied: [String]) -> String {
        "已添加账号 " + name + "，数据目录 " + dir + "。" + (copied.isEmpty ? "" : "复制了 " + copied.joined(separator: "、") + "。") + "第一次用先启动它、执行 /login 登录。"
    }
    public static func ccRemoved(_ name: String, _ dir: String) -> String { "已删除账号 " + name + " 的记录；数据目录 " + dir + " 还在。" }
    public static let ccShowInFinder = "在访达中显示"
    public static let ccOpenTerminal = "在终端中打开"
    public static let ccOpenShellOnly = "只打开终端（已设好这个账号）"
    public static let ccEditCommand = "改运行的命令…"
    public static let ccRunsCommand = "终端里运行"
    public static let ccCommandTitle = "在终端中打开时运行的命令"
    public static let ccCommandHelp = "例如 claude、caibaoai run 或别的启动工具。在你的 shell 里运行（能用 ~/.zshrc 里的别名），从家目录开始；退出后窗口留在设好这个账号的 shell 里。留空就是 claude。"
    public static let ccNoTerminal = "找不到“终端”应用"
    public static func ccOpenTerminalFailed(_ why: String) -> String { "在终端中打开失败：" + why + "。可以复制下面的启动命令到终端里运行。" }
    public static let ccCopy = "复制"
    // 每个账号的“经 caibao 联网”（v0.75 的“经第四道联网”；v0.78 起第四道就是 caibao）
    public static let ccViaCaibao = "经 caibao 联网"
    public static let ccViaCaibaoHelp = "改这个账号自己的 settings.json：env 里的代理变量指向 caibao 的本地代理（127.0.0.1:7891）；关掉时还原原来的值。Claude 出国启用与否都照常走 caibao。"
    public static let ccViaCaibaoNeedsInstall = "先在上面安装 caibao，才能打开"
    public static let ccViaCaibaoOn = "经 caibao"
    public static func ccViaCaibaoDone(_ name: String, _ path: String) -> String {
        "账号 \(name) 改为经 caibao 联网（已写进 \(path)）。已经在运行的 Claude Code 要重新打开才生效。"
    }
    public static func ccViaCaibaoUndone(_ name: String) -> String {
        "账号 \(name) 不再经 caibao 联网，settings.json 里的代理变量已还原。已经在运行的 Claude Code 要重新打开才生效。"
    }
    public static let ccViaCaibaoAgentDown = "caibao 的本地 Agent 现在不在线：这个账号连不上，先在上面看 caibao 的状态"
    public static let ccLegacyFallback = "这个账号还指向已经取消的旧第四道（127.0.0.1:47821），现在连不上：打开开关改成经 caibao，或关掉还原原来的设置。"
    public static let ccEnvHint = "每个账号固定走哪条线路：在它数据目录的 settings.json 里写 env（如 HTTPS_PROXY）。环境里设了 ANTHROPIC_API_KEY 一类的变量时会盖过各账号的登录，abroad cc-account run 会拒绝启动。"
    // caibao 线路（v0.77）：用户自己的 caibao_vps 客户端。
    public static let cbTitle = "caibao 线路"
    public static let cbSubtitle = "你自己的 caibao_vps（第四道）：打开了“经 caibao 联网”的账号经本机 Agent（127.0.0.1:7891）和你的 VPS 出去，Anthropic 看到的是 VPS 的 IP。安装只装程序和 Agent，不改任何 Claude 的配置。"
    public static let cbNotInstalled = "没装"
    public static let cbAgentUp = "Agent 在线"
    public static let cbAgentDown = "已装，Agent 不在线"
    public static let cbAgentDownHint = "caibao 装了，但本地 Agent 没在 7891 端口上：在终端执行 caibao status 看原因，或 caibao restart。"
    public static let cbInstall = "安装 caibao…"
    public static let cbReinstall = "重新安装…"
    public static let cbRefresh = "刷新"
    public static let cbFormTitle = "安装 caibao 线路"
    public static let cbFormIntro = "四样都来自你的 caibao 服务端：下载地址是 VPS 上的下载目录，relay、token、指纹是 install-relay.sh 第一次运行时打印的。"
    public static let cbFieldBase = "下载地址"
    public static let cbFieldBasePlaceholder = "https://<VPS_IP>:8788/dl"
    public static let cbFieldRelay = "relay"
    public static let cbFieldRelayPlaceholder = "<VPS_IP>:8444"
    public static let cbFieldToken = "token"
    public static let cbFieldFingerprint = "证书指纹"
    public static let cbFormNotes = "会在终端里运行 caibao 自己的安装脚本（不用 sudo）：程序装到 ~/.claude-proxy，在 ~/.zshrc 里加 PATH，Agent 装成登录自启的 LaunchAgent。不带 --initenv、--dns：默认账号的 settings.json 和 /etc/resolver 都不碰。token 只交给 caibao，存在它自己的 ~/.claude-proxy/caibao.json；Claude 出国不另存。"
    public static let cbTZNote = "直接用 caibao run claude 启动时，它默认会给 Claude 设时区和语言的环境变量，可能和 Claude 出国按出口设的系统时区不一样；不想要时执行 touch ~/.claude-proxy/notz。"
    public static let cbStartInstall = "在终端里安装"
    public static let cbStarted = "已在终端里开始安装 caibao，装完回到这里点“刷新”看状态。"
    public static let cbInstallDoneTerminal = "caibao 装好了。在 Claude 出国的账号页，对要走 caibao 的账号打开“经 caibao 联网”。"
    public static let cbInstallFailedTerminal = "caibao 没装好：看上面的输出（多半是下载地址、token 或指纹不对，或者连不上 VPS），改好后在 Claude 出国里重新安装。"
    public static let cbPressReturn = "按回车关闭这个窗口…"
    public static let cbSetupTitle = "可选：同时安装 caibao 线路"
    public static let cbSetupText = "有自己的 caibao_vps 的话，可以现在一起装上，之后在账号页对某个账号打开“经 caibao 联网”。不装也不影响 Claude 出国。"
    // 环境检测页的总览卡片和分组（2026-12-02 改版）。
    public static let envHeroPass = "环境检测全部通过"
    public static func envHeroFail(_ n: Int) -> String { "有 \(n) 个硬性项没通过" }
    public static func envHeroUnknown(_ n: Int) -> String { "有 \(n) 项暂时无法判断" }
    public static func envHeroWarn(_ n: Int) -> String { "硬性项都通过了，有 \(n) 个警告项需要留意" }
    public static let envHeroNever = "还没有检测结果"
    public static let envHeroNeverDetail = "启用后会自动检测，也可以现在检测一次"
    public static func envLastRun(_ t: String) -> String { "上次检测：" + t }
    public static func envHardPassed(_ pass: Int, _ total: Int) -> String { "硬性项 \(pass)/\(total) 通过" }
    public static func envSectionPassed(_ pass: Int, _ total: Int) -> String { "\(pass)/\(total) 通过" }
    public static let envHardFooter = "硬性项明确不通过时会关闭闸门，不能关掉。"
    public static let envWarnFooter = "警告项只提示、不影响启用；关掉的项显示“已跳过”，不算通过。"
    public static let envFixLabel = "怎么处理"
    public static let envEmptyItems = "检测一次之后，这里会列出每一项的结果和处理办法。"
    public static let envHistoryHardPass = "硬性项全部通过"
    public static let envHistoryHardFail = "硬性项没通过"
    public static let envHistoryHardOther = "硬性项无法判断"
    public static func envHistoryUntil(_ t: String) -> String { "结果保持到 " + t }
    /// 上海时间（2026-12-03 用户要求）：出国后 Mac 的系统时区跟着出口走，首页和菜单栏另外显示一份上海时间。只是显示，不改系统时区。
    public static let shanghaiLabel = "上海时间"
    public static let shanghaiCalendar: Calendar = {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "Asia/Shanghai")!
        return c
    }()
    /// “14:05（12月3日 周四）”
    public static func shanghaiClock(_ d: Date) -> String {
        let c = shanghaiCalendar
        let week = ["日", "一", "二", "三", "四", "五", "六"][c.component(.weekday, from: d) - 1]
        return String(format: "%02d:%02d", c.component(.hour, from: d), c.component(.minute, from: d)) +
            "（\(c.component(.month, from: d))月\(c.component(.day, from: d))日 周\(week)）"
    }
    public static func shanghaiLine(_ d: Date) -> String { shanghaiLabel + "：" + shanghaiClock(d) }
    /// 菜单栏图标旁边的上海时间：“上海 12月8日 周二 16:06”（2026-12-08 用户要求，和系统时钟同样的写法）。
    public static func shanghaiMenuBar(_ d: Date) -> String {
        let c = shanghaiCalendar
        let week = ["日", "一", "二", "三", "四", "五", "六"][c.component(.weekday, from: d) - 1]
        return "上海 \(c.component(.month, from: d))月\(c.component(.day, from: d))日 周\(week) " +
            String(format: "%02d:%02d", c.component(.hour, from: d), c.component(.minute, from: d))
    }
    public static let shanghaiMenuBarToggle = "菜单栏显示上海时间"
    public static let loginItemToggle = "开机时自动打开"
    public static let loginItemHelp = "开机时自动打开，菜单栏图标会排得靠右。想换位置：按住 ⌘ 拖动图标（系统时钟和控制中心总在最右边）。"
    public static let loginItemNeedsApproval = "还要在“系统设置 → 通用 → 登录项”里允许 Claude 出国。"
    public static let loginItemUnsupported = "开发时直接运行的程序不能设为登录项，装进“应用程序”后再设。"
    public static func loginItemFailed(on: Bool, reason: String) -> String {
        (on ? "设为开机时自动打开失败：" : "取消开机时自动打开失败：") + reason + "。可以在“系统设置 → 通用 → 登录项”里手动改。"
    }
    /// 把接口里的时间（RFC 3339）换成本地的短格式：今天、昨天只写时刻，今年写月日，更早写年月日。解析不了时原样返回。
    public static func envTime(_ iso: String, now: Date = Date(), calendar: Calendar = .current) -> String {
        let p = ISO8601DateFormatter()
        p.formatOptions = [.withInternetDateTime]
        var d = p.date(from: iso)
        if d == nil { p.formatOptions = [.withInternetDateTime, .withFractionalSeconds]; d = p.date(from: iso) }
        guard let d else { return iso }
        let hm = String(format: "%02d:%02d", calendar.component(.hour, from: d), calendar.component(.minute, from: d))
        if calendar.isDate(d, inSameDayAs: now) { return "今天 " + hm }
        if let y = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(d, inSameDayAs: y) { return "昨天 " + hm }
        let md = "\(calendar.component(.month, from: d))月\(calendar.component(.day, from: d))日 " + hm
        if calendar.component(.year, from: d) == calendar.component(.year, from: now) { return md }
        return "\(calendar.component(.year, from: d))年" + md
    }
    public static let hardItemLocked = "硬性项不能关掉：它们明确不通过时会关闭闸门，保护不能由开关绕过"
    public static let resultPass = "通过"
    public static let resultFail = "不通过"
    public static let resultUnknown = "无法判断"
    public static let resultSkipped = "已跳过"
    public static let regionTitle = "地区"
    public static func regionTarget(_ tz: String, _ lang: String, _ locale: String) -> String { "时区 \(tz)，语言 \(lang)，地区格式 \(locale)" }
    public static let regionSourceExit = "跟随出口"
    public static let regionSourceManual = "手动指定"
    public static let regionSource = "来源"
    public static let regionNone = "还没有锁定目标地区"
    public static let regionTimezone = "时区（例如 America/Los_Angeles）"
    public static let regionLang = "语言（例如 en-US）"
    public static let regionSet = "切换到这个地区"
    public static let regionFollowExit = "跟随出口"
    public static let regionFormIncomplete = "请填写时区和语言"
    public static let regionSwitched = "地区已切换"
    public static let regionPending = "待还原的项（网络已恢复，这些还没还原，后台会自动重试）"
    public static let enginesTitle = "引擎与虚拟机"
    public static let vmUnreachable = "虚拟机不可达"
    public static let vmVersion = "agent 版本"
    public static let vmKernel = "内核"
    public static let vmUptime = "运行时间"
    public static let vmBootChanged = "虚拟机重启过"
    /// 由 abroadd 管理虚拟机时的阶段名称（M6-2a；不认识的原样显示）。
    public static func vmPhaseName(_ code: String) -> String {
        switch code {
        case "idle": return "不需要（未启用或已回国）"
        case "starting": return "正在启动"
        case "running": return "运行中"
        case "unhealthy": return "健康检查不通过"
        case "backoff": return "等待重新启动"
        case "stopping": return "正在关闭"
        case "failed": return "连续启动失败，已停止重启（保持断网）"
        case "stuck": return "关闭不了，没有再启动新的"
        default: return code
        }
    }
    public static func vmManagerLine(_ phase: String, _ restarts: Int64) -> String { "虚拟机：" + vmPhaseName(phase) + "（重新启动 \(restarts) 次）" }
    public static let vmLastError = "最近一次失败"
    /// 借用虚拟机（v0.70）：未启用时应用主代理、检查主代理临时启动虚拟机，检查完自动关闭。
    public static let vmBorrowed = "临时运行：做出口检查，结束后自动关闭"
    /// 借用虚拟机的进度（状态里的 borrow.step；不认识或没有时为 nil）。
    public static func borrowStep(_ step: String?) -> String? {
        switch step {
        case "starting": return "正在启动虚拟机（第一次可能要一两分钟）"
        case "pushing": return "正在下发主代理"
        case "checking": return "正在检查出口"
        case "stopping": return "正在关闭虚拟机"
        default: return nil
        }
    }
    /// 经虚拟机的检查做不成时，按稳定的代码给一句标题（后台的原文照常显示在下面）。
    public static func borrowFailureTitle(_ code: ApiErrorCode?) -> String? {
        switch code {
        case .vmUnavailable: return "虚拟机没起来"
        case .mainPushFailed: return "主代理配置没下发成功"
        case .mainUnreachable: return "主代理不通"
        case .noMainSelected: return "还没有选主代理节点"
        case .stateIncomplete: return "上一次启用或回国没有完成"
        default: return nil
        }
    }
    public static func engineLine(_ name: String, _ state: String, _ restarts: Int64) -> String { "\(name)：\(state)（重启 \(restarts) 次）" }
    public static func seconds(_ s: Int64) -> String { "\(s) 秒" }
    public static let settingsGeneral = "通用"
    public static let settingsEnv = "环境检测"
    public static let settingsClaude = "回国与 Claude"
    public static let settingsAdvanced = "高级"
    public static let signatureDisabled = "调用方签名校验：未启用"
    public static let cliTitle = "命令行工具"
    public static let cliPath = "/usr/local/bin/abroad（开发安装脚本会放到这里；没装时在仓库里 go build ./cmd/abroad）"
    public static let cliUsage = "abroad status 查看状态；sudo abroad restore 一键回国；abroad --help 看全部用法"
    public static let processList = "进程清单"
    public static let processListLater = "要结束的 Claude 进程清单在一键回国的确认框里列出；单独查看的页面在以后的版本提供"
    public static let processListNone = "现在没有要结束的 Claude 进程"
    public static func actionExit(_ tag: String) -> String { "分流出口 " + tag }
    public static let launchControl = "启动管控"
    // M6-3：第一层（Claude 域名解析锁）
    public static let uninstalledError = "操作失败：Claude 出国已经一键卸载。要继续使用请重新安装。"
    public static let claudeDomainsTitle = "Claude 访问过的域名"
    public static let claudeDomainsNone = "还没有记录"
    public static let claudeDomainsClear = "清空"
    public static func claudeDomainLine(_ d: String, _ n: Int) -> String { d + "（\(n) 次）" }
    public static let launchControlOff = "未启用：这次安装没有打开启动管控（开发用的运行方式）"
    public static let resolverLockTitle = "第一层：Claude 域名解析锁"
    public static let resolverLockUnknown = "后台没有报告解析锁的状态"
    public static let resolverLockNotWritten = "还没有写入（首次准备时写入）"
    public static func resolverLockEffective(_ doms: [String]) -> String { "生效中：" + doms.joined(separator: "、") + "（只锁内置的 Claude 域名；你在规则里追加的置顶域名不在锁里）" }
    public static let resolverLockNotEffective = "未生效"
    public static func resolverLockProblem(_ domain: String, _ kind: String) -> String {
        switch kind {
        case "missing": return domain + " 的锁文件不在了"
        case "modified": return domain + " 的锁文件被改过"
        case "permission": return domain + " 的锁文件权限不对"
        default: return domain + " " + kind
        }
    }
    // M6-4b：打开 Claude、启动管控
    public static let openClaudeButton = "打开 Claude"
    public static let openClaudeNotEnabled = "已启用之后才能打开 Claude"
    public static let openClaudeEnvNotPassed = "环境检测的硬性项还没有全部通过"
    public static let openClaudeGateClosed = "现在代理流量关着（出口检查或接管有问题）"
    public static let browsersRunning = "正在运行的浏览器（其中打开的 Claude 页面请自行关闭）"
    public static let killBrowsersOption = "同时强制退出下面确认过的浏览器（未保存的表单内容会丢失）"
    public static let launchGuardUnknown = "后台没有报告启动管控的状态"
    public static let launchGuardAllowed = "现在允许启动 Claude"
    public static let launchGuardBlocked = "现在不允许启动 Claude：打开后会被马上结束"
    public static func launchGuardLayer(_ name: String, _ on: Bool) -> String { name + "：" + (on ? "生效" : "未生效") }
    public static func launchGuardCoverage(_ name: String, _ status: String, _ reason: String) -> String {
        let s: String
        switch status {
        case "covered": s = "覆盖"
        case "not_covered": s = "不覆盖"
        case "by_signature": s = "视签名而定"
        default: s = "未知"
        }
        return "· " + name + "：" + s + "。" + reason
    }
    public static func launchGuardRecent(_ n: Int) -> String { "最近拦下 \(n) 次" }
    // M6-11b：回国拦截（回国后 pf 只拦 Anthropic 登记的地址段；设计 10.2 第五道）。
    public static let returnBlockTitle = "回国拦截"
    public static let returnBlockConsequence = "回国后，本机任何程序（包括浏览器）都连不上 Anthropic 登记的地址段；本机另有代理软件接管时拦不住。只有卸载才解除。"
    public static func returnBlockActive(_ nets: [String]) -> String { "生效中：拦 " + nets.joined(separator: "、") }
    public static func returnBlockOn(_ nets: [String]) -> String { "已打开：回国后拦 " + nets.joined(separator: "、") }
    public static let returnBlockTestTag = "测试段（开发构建）：只拦文档保留的地址，不影响真实的 Claude"
    public static let returnBlockOff = "未启用（首次准备没完成，或已经卸载）"
    public static let returnBlockHomeTitle = "已拦截 Anthropic 的地址"
    public static let returnBlockHome = "本机直连 Anthropic 的地址已被拦截（回国拦截，只有卸载才解除）"
    public static let loginItemHint = "如果 Claude 设了“登录时打开”，请在 Claude 的设置里关掉：开机时它会比 Claude 出国先起来，会被拦下"
    // M6-7：程序完整性（没有付费开发者账号，用清单校验代替系统签名校验）
    public static let integrityTitle = "程序完整性"
    public static let integrityAlertTitle = "程序文件不完整，不能启用"
    public static func integrityAlert(_ items: [String]) -> String {
        "Claude 出国的程序或虚拟机镜像被改过或损坏（" + items.joined(separator: "、") + "）。现在只保留断网规则、不接管网络，也不能启用。请重新安装 Claude 出国；需要先上网时点“一键回国”。"
    }
    public static let notifyIntegrityFailed = "程序或虚拟机镜像被改过或损坏：只保留断网规则，不能启用。请重新安装；需要先上网时点“一键回国”。"
    public static let integrityUnknown = "后台没有报告完整性校验"
    public static let integrityOK = "按清单校验通过（未使用系统签名校验）"
    public static func integrityNotChecked(_ why: String) -> String { "没有校验：" + why }
    public static func integrityFailed(_ items: [String]) -> String {
        "校验不通过：" + items.joined(separator: "、") + "。只保留断网规则、不能启用，请重新安装。"
    }
    public static func integrityItem(_ file: String, _ kind: String) -> String {
        switch kind {
        case "missing": return file + " 不见了"
        case "mismatch": return file + " 内容不对"
        default: return "完整性清单被改过或读不出"
        }
    }
    // M6-8a：首次准备（写入解析锁；v0.68 起不写托管设置）
    public static let prepareTitle = "首次准备"
    public static let prepareDone = "已完成"
    public static let prepareNotDone = "没有完成（后台下次启动时重试）"
    // ---- v0.76：严格管控（默认关）----
    public static let strictTitle = "严格管控"
    /// 打开的后果（和后台 daemon.StrictControlConsequences 逐字相同，Go 的测试对照）。
    public static let strictConsequences = [
        "只要不在“已启用”状态，这台 Mac 上的 Claude（桌面版、原生安装的 Claude Code）一启动就会被结束，回国时也会被结束。",
        "Claude 的域名只能经 Claude 出国解析，回国后解析不了。",
        "回国后，本机任何程序都连不上 Anthropic 登记的地址段，经本机别的代理线路、VPN 隧道运行的也一样。",
        "现在就是回国状态时，打开后马上生效：正在运行的 Claude 会被结束，正在用的 Claude Code 会话会断。",
    ]
    public static let strictOffConsequence = "关掉后：删掉 Claude 域名解析锁、清掉回国拦截，不在“已启用”时也不再结束 Claude；本机经别的线路运行的 Claude 照常可用。"
    public static let strictOff = "未开启（默认）：不结束 Claude、不锁 Claude 域名、回国后不拦 Anthropic 地址段；本机经别的线路运行的 Claude 照常可用"
    public static let strictOn = "已打开：不在“已启用”时结束 Claude、锁住 Claude 域名，回国后拦掉 Anthropic 地址段"
    public static let strictPending = "已打开，但首次准备没有完成："
    public static let strictTurnOn = "打开严格管控…"
    public static let strictTurnOff = "关掉严格管控…"
    public static let strictSecondTitle = "再确认一次：打开严格管控？"
    public static let strictSecondMessage = "打开后，只要不在“已启用”状态，Claude 一启动就会被结束，回国后 Claude 和经别的线路运行的 Claude Code 都连不上。现在是回国状态的话，正在用的 Claude Code 会话会马上断开。"
    public static let strictSecondConfirm = "确认打开"
    public static let strictLayerOff = "严格管控关着，这一层不起作用"
    public static func resolverLockConflicts(_ doms: [String]) -> String { "有别的软件写的同名文件：" + doms.joined(separator: "、") + "（这些域名不受锁保护）" }
    public static let uninstall = "卸载"
    public static let uninstallInInstaller = "应用里卸载：上面“后台服务”一栏的“卸载 Claude 出国…”（会先列出要做的事，确认后输一次管理员密码）；也可以在终端里执行开发安装的卸载脚本 sudo scripts/m6/install/uninstall.sh"
    public static let diagnostics = "诊断包"
    // 补齐五：应用里导出诊断包。
    public static let diagnosticsExport = "导出诊断包…"
    public static let diagnosticsIncludeDomains = "包含 Claude 访问过的域名清单"
    public static let diagnosticsHelp = "诊断包是后台整理好的脱敏材料：版本、状态、最近一次环境检测和检测历史、启动管控。不含出口 IP、订阅地址、节点地址和密码；默认不含 Claude 访问过的域名（勾选上面一项才带）。应用打不开时，也可以在终端里执行 abroad diagnostics > 诊断包.json（加 --include-domains 带域名清单）。"
    public static func diagnosticsFileName(_ stamp: String) -> String { "诊断包-" + stamp + ".json" }
    public static func diagnosticsSaved(_ name: String) -> String { "已保存：" + name }
    public static let diagnosticsBackendDown = "导出诊断包失败：后台服务没有运行。请确认后台服务在运行后再试；也可以在终端里执行 abroad diagnostics。"
    public static func diagnosticsBackendError(_ why: String) -> String { "导出诊断包失败：后台没有给出诊断包（" + why + "）。请稍后再试；也可以在终端里执行 abroad diagnostics。" }
    public static func diagnosticsWriteFailed(_ why: String) -> String { "导出诊断包失败：文件没有写成（" + why + "）。请换一个位置再试。" }
    public static let deviceCheckHint = "按需运行：扫描随中文办公软件安装的字体（只提示，不影响放行）"
    public static let deviceCheckRun = "运行设备体检"
    public static let deviceCheckClean = "没有发现随中文办公软件安装的字体"
    public static func deviceCheckFound(_ n: Int) -> String { "发现 \(n) 个随中文办公软件安装的字体：" }
    public static func deviceCheckLine(_ loc: String, _ font: String, _ file: String) -> String { "· " + loc + "：" + font + "（" + file + "）" }
    public static let unreachableTitle = "后台服务没有运行"
    public static let unsupportedTitle = "这个模式不提供"
    public static let retry = "重试"
    public static let listSeparator = "、"

    // 确认框与通知（M5-10）
    public static func confirmRemaining(_ s: Int) -> String { "确认码 \(s) 秒内有效" }
    public static func confirmWait(_ s: Int) -> String { "\(s) 秒后可以确认" }
    public static let confirmExpired = "已过期，请重新发起"
    public static let confirmRefreshed = "确认码已失效，下面是重新取到的内容（可能有变化），请再确认一次"
    public static let notificationsToggle = "发送通知（保护断开和恢复、更换主代理失败、回国完成、地区就绪）"
    public static let openClaude = "打开 Claude"
    public static func notificationTitle(_ k: NotificationKind) -> String {
        switch k {
        case .protectionLost: return "保护断开"
        case .protectionRestored: return "保护已恢复"
        case .switchRolledBack: return "更换主代理失败"
        case .switchRollbackIncomplete: return "更换主代理失败"
        case .restoreDone: return "已回国"
        case .regionReady: return "地区已就绪"
        case .launchBlocked: return "已阻止 Claude 启动"
        case .integrityFailed: return "程序文件不完整"
        case .udpUnavailable: return "主代理的 UDP 不可用"
        case .exitFallback: return "分流出口不可用"
        }
    }
    // 补齐二：UDP 不可用、分流出口回退到主代理（只用出口标签和应用 ID，不出现任何地址）。
    public static let udpUnavailableTitle = "主代理的 UDP 不可用"
    public static let udpUnavailableDetail = "语音、视频通话和部分游戏会不通；换一个支持 UDP 的节点可以恢复。"
    public static func udpLabel(_ state: String?) -> String {
        switch state {
        case "available": return "UDP 可用"
        case "unavailable": return "UDP 不可用"
        // v0.79a：节点列表的两个补充取值（状态里的 main_udp 没有）
        case "not_carried": return "UDP 会被拦截（节点不支持）"
        case "untested": return "UDP 待测（启用后自动测）"
        default: return "UDP 还不知道"
        }
    }
    public static func fallbackMark(_ exit: String) -> String { "分流出口 " + exit + " 现在不可用，流量改走主代理" }
    public static func exitAffected(_ apps: [String]) -> String { "受影响的规则：" + apps.joined(separator: "、") + "（流量改走主代理）" }
    public static let notifyUDPUnavailable = "主代理的 UDP 不可用：语音、视频通话和部分游戏会不通。换一个支持 UDP 的节点可以恢复。"
    public static func notifyExitFallback(_ exit: String, _ n: Int) -> String { "分流出口 " + exit + " 不可用：" + String(n) + " 条规则的流量改走主代理。" }
    public static func notifyProtectionLost(_ reason: String, _ detail: String) -> String {
        "代理流量已关闭：" + reason + (detail.isEmpty ? "" : "（" + detail + "）")
    }
    /// 闸门原因代码的名称（不认识的代码显示“其他原因”，不回显代码）。
    public static func gateReasonName(_ code: String) -> String {
        switch code {
        case "takeover": return "本机接管出了问题"
        case "exit_check": return "主代理的出口检查没有通过"
        case "env_check": return "环境检测的硬性项没有通过"
        case "state": return "没有启用"
        case "main_proxy_switch": return "正在更换主代理"
        case "vm": return "虚拟机没有运行或不健康"
        case "integrity": return "程序文件不完整（要重新安装）"
        default: return gateReasonOther
        }
    }
    public static let gateReasonOther = "其他原因"
    /// state 这个原因按状态说（已停用、正在启用……）。
    public static func gateStateReason(_ state: String) -> String {
        switch state {
        case "DISABLED": return "已停用"
        case "ENABLING": return "正在启用"
        case "RESTORING": return "正在回国"
        case "RESTORED": return "已回国"
        default: return gateReasonName("state")
        }
    }
    /// 首页的“关闭原因”一行：原因一律经文字表转成中文（state 按状态说，不认识的写“其他原因”，同样的只写一次）；
    /// 已回国时不显示（顶部已有回国拦截的横幅、状态写着“已回国”），没有原因时也不显示。
    public static func homeGateLine(reasons: [String], state: String) -> String? {
        guard state != "RESTORED", !reasons.isEmpty else { return nil }
        var names: [String] = []
        for r in reasons {
            let n = r == "state" ? gateStateReason(state) : gateReasonName(r)
            if !names.contains(n) { names.append(n) }
        }
        return gateReasons + "：" + names.joined(separator: "、")
    }
    public static let confirmNotNeededDone = "这次不需要确认，已完成"
    public static let confirmSubmitting = "正在执行…"
    public static let notifyProtectionRestored = "代理流量已恢复"
    public static let notifySwitchRolledBack = "已经回到原来的主代理"
    public static let notifySwitchRollbackIncomplete = "恢复原来的主代理没有完成，稍后会自动重试"
    public static let notifyRestoreDone = "本机网络已恢复"
    public static func notifyRestorePending(_ items: [String]) -> String { "本机网络已恢复；还没还原：" + items.joined(separator: "、") + "（后台会自动重试）" }
    // M6-4b-1 返工：启动管控拦下 Claude 时的通知（回国状态那一句取自设计 10.2 第三层）。
    public static let notifyLaunchBlockedRestored = "现在是本机网络（已回国），不允许启动 Claude。要使用 Claude，请先启用 Claude 出国；如果不再使用，可以在设置里一键卸载。"
    public static let notifyLaunchBlockedEnv = "环境检测通过前不允许启动 Claude，刚打开的 Claude 已结束。检测通过后再打开。"
    public static func browsersStillOpen(_ names: [String]) -> String {
        "这些浏览器还开着：" + names.joined(separator: "、") + "，其中的 Claude 页面请自行关闭"
    }
    public static let notifyRegionReady = "时区和语言已写入，环境检测通过，可以打开 Claude 了"

    public static func titleLine(_ phase: String) -> String { appName + "：" + phase }
    public static func exitLine(_ ip: String, _ place: String) -> String { mainExit + "：" + ip + "（" + place + "）" }
    public static func exitNoteLine(_ note: String) -> String { mainExit + "：" + note }
    public static func placeLine(_ place: String, _ tz: String) -> String { place + (tz.isEmpty ? "" : "，" + tz) }
    public static func regionLine(_ tz: String, _ lang: String) -> String { region + "：" + tz + "，" + lang }
    public static func sourceLine(kind: String, nodes: Int, updated: String) -> String {
        (kind == "subscription" ? addSubscription : addLocalFile) + " · \(nodes) 个节点 · 更新于 " + updated
    }
    public static func nodeLine(_ name: String, _ type: String, _ source: String) -> String { name + "（" + type + "，" + source + "）" }

    public static func processCount(_ n: Int) -> String { "\(n) 个" }
    public static func regionFromTo(_ from: String, _ to: String) -> String { "\(from) → \(to)" }

    // 按原型改样式（2026-11-27）：侧边栏、首页状态卡片、各页分组的标题。
    public static let navOverview = "总览"
    public static let navGroupNetwork = "网络"
    public static let navGroupEnvironment = "环境"
    public static let navGroupSystem = "系统"
    public static let homeExitIP = "出口 IP"
    public static let homePlace = "位置与时区"
    public static let vmSection = "虚拟机"
    public static let enginesSection = "引擎"
    public static let regionManualSection = "手动指定"
    public static let backendRunning = "后台服务已连上"
}

// ---- B0（v0.71b）：应用里经系统密码框执行敏感操作 ----
extension L10n {
    public static let privExecute = "执行"
    public static let privInTerminal = "在终端执行"
    public static let privClose = "关闭"
    public static let privRunning = "正在执行，请输入管理员密码……"
    public static let privHow = "点“执行”后会弹出系统的管理员密码框，以管理员身份运行已安装的命令行（同一次打开应用后约 5 分钟内再执行不再询问密码）。"
    public static let privRecheck = "执行时会按当时的情况重新列出；之后新启动的 Claude 也会被结束。"
    public static let privInputFile = "要交给命令行的文件（只显示路径；执行时核对内容没有被改过）："
    public static let privSucceeded = "已完成"
    public static let privCancelled = "已取消，什么都没有改动"
    public static let privOutput = "命令行的输出："
    public static let privBadChars = "参数里有不支持的字符（换行或控制字符），没有执行"
    public static let privUnavailable = "没法弹出系统密码框执行，请改在终端执行"
    public static let privEnableBlocked = "现在不能启用："
    public static let privEnableNoChange = "启用会接管本机网络；地区不会变，不结束任何进程。"
    public static let privEnableAlready = "已经是启用状态。"
    public static let privScriptFailed = "系统密码框的脚本没能准备好"
    public static func privErrorNumber(_ n: Int) -> String { "系统返回错误 \(n)" }
    /// 系统密码框里的提示（标题栏里是应用名）。
    public static func privPrompt(_ what: String) -> String { "Claude 出国要以管理员身份执行：\(what)" }
    /// 退出码（命令行 0–7，加我们的 31、32）对应的说明。
    public static func privExit(_ code: Int) -> String {
        switch code {
        case 0: return "已完成"
        case 1: return "执行失败（后台服务回了错误，见下面的输出）"
        case 2: return "命令行不认识这个操作：后台服务的版本比应用旧，请先升级（scripts/dev/reinstall.sh）"
        case 3: return "被拒绝：权限不够"
        case 4: return "需要确认，没有执行"
        case 5: return "有别的操作在进行，请等它完成后再试"
        case 6: return "连不上后台服务"
        case 7: return "这个操作在以后的版本提供"
        case 31: return "已安装的命令行不对（不是 root 的或别人可写），没有执行"
        case 32: return "输入文件在确认后被改动过，请重新操作"
        case 34: return "没能建立管理员的临时目录，没有执行"
        default: return "执行失败（退出码 \(code)）"
        }
    }
    /// 两步合成的命令里前一步失败：停在第几步、后面的没有执行。
    public static func privStoppedAt(_ n: Int, of total: Int, step: String) -> String {
        n < total ? "停在第 \(n) 步（abroad \(step)），后面的步骤没有执行" : "第 \(n) 步（abroad \(step)）失败"
    }
    /// 失败了、但命令行什么都没有输出。
    public static let privNoOutput = "命令行没有给出说明（标准输出和标准错误都是空的）"
    /// 确认框的标题（做什么）。
    /// names：节点、来源的 ID → 名字（确认框里显示名字，找不到才显示 ID；交给命令行的参数仍是 ID）。
    public static func privTitle(_ op: SensitiveOperation, names: [String: String] = [:]) -> String {
        let nm = { (id: String) in names[id].flatMap { $0.isEmpty ? nil : $0 } ?? id }
        switch op {
        case .enable: return "启用（接管本机网络）"
        case .restore, .restoreWith: return "回国（恢复本机网络）"
        case .mainApply: return "应用主代理"
        case let .regionSet(tz, lang): return "切换地区到 \(tz)、\(lang)"
        case .regionAuto: return "地区改为跟随出口"
        case let .addSourceFile(_, name), let .addSourceURLFile(_, name, _): return "添加主代理来源“\(name)”"
        case let .addNodeFile(_, name): return "添加节点“\(name)”"
        case let .removeSource(id): return "删除主代理来源 \(nm(id))"
        case let .mainUse(node, via): return via.isEmpty ? "主代理换成节点 \(nm(node))" : "主代理换成节点 \(nm(node))（经 \(via.map(nm).joined(separator: " → "))）"
        case let .lanConfirm(node): return "确认局域网节点 \(nm(node))"
        case let .exitAdd(tag, kind, _): return "添加分流出口 \(tag)（\(kind)）"
        case let .exitRemove(tag): return "删除分流出口 \(tag)"
        case let .appSet(app, action): return "应用 \(app) 改为 \(action)"
        case let .appRemove(app): return "删除应用 \(app) 的规则"
        case let .ruleListAdd(kind, item): return "规则名单（\(kind)）加上 \(item)"
        case let .ruleListRemove(kind, item): return "规则名单（\(kind)）去掉 \(item)"
        case let .udp443(on): return on ? "拦截 UDP 443" : "不再拦截 UDP 443"
        case let .allowLAN(on): return on ? "打开“允许局域网”" : "关掉“允许局域网”"
        case let .strictControl(on): return on ? "打开严格管控" : "关掉严格管控"
        }
    }
    /// 确认框里的现状和后果（不含后台给的预览）。
    public static func privConsequences(_ op: SensitiveOperation) -> [String] {
        switch op {
        case .enable: return []
        case .restore, .restoreWith: return [returnBlockConsequence]
        case .mainApply: return ["会经虚拟机里的主代理做一次出口检查并建立出口基准；已启用时会先关闸门、换第一跳，失败回到原来的主代理。"]
        case .regionSet, .regionAuto: return ["已启用且地区会变时，会结束正在运行的 Claude 并改 Mac 的时区和语言。"]
        case .addSourceFile, .addSourceURLFile, .addNodeFile: return ["订阅地址、节点和密码只经文件交给命令行，不出现在命令里。"]
        case .removeSource: return ["正在作为主代理的来源不能删。"]
        case .mainUse: return ["已启用时会先关闸门、换第一跳、下发并检查，失败回到原来的主代理。"]
        case .lanConfirm: return ["确认后，主代理的第一跳可以是这个局域网地址。"]
        case .exitAdd: return ["出口配置只经文件交给命令行，不出现在命令里。"]
        case .exitRemove: return ["规则里引用它的应用会回到主代理。"]
        case .appSet, .appRemove, .ruleListAdd, .ruleListRemove, .udp443: return ["改的是分流规则：放松保护的改动要本人授权。"]
        case let .allowLAN(on): return on ? ["现在：关。打开后，局域网里的设备（打印机、NAS、路由器后台）可以直连。"] : ["关掉后更严：局域网地址也一律走代理或拦截。"]
        case let .strictControl(on): return on ? strictConsequences : [strictOffConsequence]
        }
    }
}

// ---- 阶段 B（v0.71c）：应用里安装、升级、卸载后台服务；B0 建议改⑤ 的“现在：…” ----
extension L10n {
    public static func privNow(_ s: String) -> String { "现在：\(s)" }
    public static let privNowNone = "没有"
    public static let privNowOn = "开"
    public static let privNowOff = "关"
    public static let privNowRegionNone = "没有锁定目标地区（跟随出口）"
    public static func privNowMain(_ sel: String, applied: Bool, sources: Int) -> String {
        "主代理选的是 \(sel)（\(applied ? "已下发" : "还没有下发")），共 \(sources) 个来源"
    }
    public static func privNowNoRule(_ app: String) -> String { "\(app) 没有单独的规则（按默认）" }
    public static func privNowInList(_ item: String, _ inList: Bool, count: Int) -> String {
        (inList ? "\(item) 已在名单里" : "\(item) 不在名单里") + "（名单共 \(count) 项）"
    }

    public static let serviceSection = "后台服务"
    public static let serviceInstallButton = "安装后台服务…"
    public static let serviceUpgradeButton = "完成升级…"
    public static let serviceUninstallButton = "卸载 Claude 出国…"
    public static let serviceNoPayload = "这份应用包里没有后台服务的安装文件（用 scripts/dev/build-app.sh 构建的应用才有）。"
    public static let serviceNotInstalled = "后台服务没有安装，或没有在运行。"
    public static let serviceUpToDate = "后台服务和应用是同一个版本。"
    public static func serviceUpgradeAvailable(_ old: String, _ new: String) -> String { "应用已经是新版本，还差后台服务：\(old) → \(new)。点“完成升级”输一次密码（主代理和设置都保留）" }
    public static func serviceUnknownVersion(_ new: String) -> String { "应用已经是新版本，后台服务的版本不明（是加版本号之前装的）；点“完成升级”换成 \(new)（升级前会再确认一次）" }
    public static func serviceFormatDiffers(_ old: Int, _ new: Int) -> String { "状态格式变了（后台 \(old)、应用里的 \(new)），不能原地升级：要先卸载再重装（主代理和设置要重新配置）" }
    public static func serviceDaemonNewer(_ old: String, _ new: String) -> String { "后台服务（\(old)）比这个应用里的（\(new)）还新：不降级" }
    public static let serviceBlockedEnabled = "应用已经是新版本，后台服务还是旧的；已启用时不能完成升级：请先停用（不用回国），完成升级后再启用"
    public static let serviceBlockedTransition = "正在启用或回国，等它完成再升级"
    public static let serviceBlockedBorrow = "正在借用虚拟机（应用主代理或检查主代理），等它完成再升级"
    public static let serviceBlockedBusy = "正在进行别的操作，等它完成再升级"
    public static let serviceBlockedUninstall = "正在卸载或已经卸载过，不能升级"
    public static let serviceBlockedCorrupt = "后台服务的状态文件读不出来，不能原地升级：请卸载后重新安装"
    public static let serviceUnknownWarning = "后台服务的版本不明（是加版本号之前装的）。确认要升级吗？"
    public static let serviceUpgradeKeeps = "只换程序、镜像、完整性清单和后台服务的配置；主代理来源和选择、规则、分流出口、地区、各开关都保留。"
    public static let serviceUpgradeStops = "期间后台服务会停一下（不会断网、不会接管网络）；任何一步失败都会退回旧版本。"
    public static let serviceInstallWhat = "把后台服务装到这台 Mac 上（程序、虚拟机镜像、专用用户 _abroad、两个后台服务），装完是“已回国”状态，不会断网。"
    public static let serviceBoundary = "这个应用没有签名：应用包里的东西可信程度等于你的用户账户本身。密码框能拦住别的程序悄悄安装，但拦不住在你点“执行”之前改掉应用包内容的程序。"
    public static let serviceUninstallWhat = "卸载会结束下面的 Claude 进程、恢复本机网络、解除 Claude 启动管控，并删除后台服务、专用用户和数据（主代理和设置都会清空）。"
    public static let serviceRemoves = "会删除的东西："
    public static let serviceUninstalledTrash = "卸载完成。应用 /Applications/ClaudeAbroad.app 留着，不需要的话可以自己移到废纸篓。"
    public static func serviceTitle(_ a: ServiceAction) -> String {
        switch a {
        case .install: return "安装 Claude 出国的后台服务"
        case .upgrade: return "升级 Claude 出国的后台服务"
        case .uninstall: return "卸载 Claude 出国"
        }
    }
    /// 系统密码框里的提示（计划 3.5 ③）。
    public static func servicePrompt(_ a: ServiceAction) -> String {
        switch a {
        case .install, .upgrade: return "安装 / 升级 Claude 出国的后台服务（会以管理员身份运行）"
        case .uninstall: return "卸载 Claude 出国的后台服务并恢复本机网络（会以管理员身份运行）"
        }
    }
    /// 安装脚本、卸载脚本的退出码对应的说明。
    public static func serviceExit(_ code: Int, _ a: ServiceAction) -> String {
        switch (code, a) {
        case (0, .install): return "安装完成。接下来添加主代理来源、选节点并应用。"
        case (0, .upgrade): return "升级完成，主代理和设置都保留。"
        case (0, .uninstall): return serviceUninstalledTrash
        case (3, _): return "前提不满足，什么都没有改动（原因见下面的输出）"
        case (10, _): return "现在的状态不允许升级，什么都没有改动（原因见下面的输出）"
        case (11, _): return "后台服务不比应用里的旧：不降级，什么都没有改动"
        case (13, _): return "状态格式变了，不能原地升级：请先卸载再重装"
        case (14, _): return "后台服务的版本不明，没有确认：什么都没有改动"
        case (20, _): return "升级失败，已经退回旧版本（主代理和设置都在；原因见下面的输出）"
        case (21, _): return "升级失败，退回旧版本也没有完成：请按 docs/emergency.md 处理，再升级一次会先接着退回"
        case (30, _): return "这份安装太旧（安装目录里没有卸载脚本）：请先升级后台服务，或在终端执行 sudo scripts/m6/install/uninstall.sh"
        case (31, _): return "已安装的卸载脚本不对（不是 root 的或别人可写），没有执行"
        case (33, _): return "应用包里的安装文件不完整或被改动过，什么都没有改动：请重新构建应用（scripts/dev/build-app.sh）"
        case (_, .uninstall): return "卸载没有完成（退出码 \(code)）：原因见下面的输出，可以重试，或按 docs/emergency.md 处理"
        default: return "执行失败（退出码 \(code)），原因见下面的输出"
        }
    }
}

// MARK: - 联网记录、Claude 域名（v0.80）

public extension L10n {
    static let netlogTitle = "联网记录"
    static let claudeTrafficTitle = "Claude 域名"
    static let navGroupRecords = "记录"

    static let nlNeedsUpgrade = "后台服务的版本比应用旧，还没有联网记录：请点窗口顶上的“升级”（或重新安装）后再打开这一页。"
    static let nlHeroOn = "正在记录"
    static let nlHeroOff = "没在记录"
    static let nlStart = "开始记录"
    static let nlStop = "停止"
    static let nlClear = "清空"
    static let nlMinutesLabel = "记录时长"
    static func nlMinutes(_ m: Int) -> String { m >= 60 && m % 60 == 0 ? "\(m / 60) 小时" : "\(m) 分钟" }
    static func nlRecordingUntil(_ t: String) -> String { t.isEmpty ? "正在记录" : "正在记录，到 \(t) 自动停" }
    static let nlNotRecording = "没在记录：点“开始记录”，然后去用一下要核对的应用"
    static func nlDropped(_ n: Int64) -> String { "；较早的 \(n) 条已被挤掉" }
    static let nlNotEnabled = "；现在不是“已出国”状态，出国网卡没有接管，不会有新记录"
    static let nlStatRecords = "记录"
    static let nlStatProxied = "走代理"
    static let nlStatDirect = "直连"
    static let nlStatBlocked = "拦截或被拒"
    static let nlStatFailed = "没接通"
    static let nlStatApps = "应用"

    static let nlModeRecords = "按时间逐条"
    static let nlModeApps = "分组"
    static let nlKindConn = "访问"
    static let nlKindDNS = "DNS"
    static let nlFilterApp = "应用（名字里的一段）"
    static let nlFilterDomain = "域名（名字里的一段）"
    static let nlProblemsOnly = "只看直连、拦截和出错的"
    static let nlClaudeOnly = "只看 Claude"
    static let nlEmpty = "没有符合条件的记录"
    static func nlShowing(_ n: Int, limit: Int) -> String { n >= limit ? "显示最新的 \(n) 条" : "共 \(n) 条" }
    static let nlAppsSection = "访问：按应用 → 域名或 IP（Claude 在最前）"
    static let nlDNSSection = "DNS 查询：按域名（次数多的在前）"
    static let nlDNSRecordsSection = "DNS 查询（最新的在上面）"
    static let nlConnRecordsSection = "访问（最新的在上面）"
    static let nlExpandAll = "全部展开"
    static let nlCollapseAll = "全部收起"
    static let nlTargetLoading = "正在取这一行的连接…"
    static let nlTargetEmpty = "没有符合条件的连接（可能已被新记录挤掉）"
    static func nlTargetLimited(_ n: Int) -> String { "只显示最新的 \(n) 条" }
    static let nlNoteSection = "说明"

    static let nlActionMain = "主代理"
    static func nlActionExit(_ tag: String) -> String { "出口 \(tag)" }
    static let nlActionDirect = "直连"
    static let nlActionBlock = "拦截"
    static let nlActionRejected = "被拒"
    static let nlDNS = "DNS"
    static func nlAnswer(_ a: String) -> String {
        switch a {
        case "fake": return "假地址"
        case "real": return "真实地址"
        case "empty": return "空应答"
        default: return a
        }
    }
    static func nlReason(_ r: String) -> String {
        switch r {
        case "rule_block": return "规则拦截"
        case "local_domain": return "本地域名"
        case "offline": return "离线放行"
        case "rule": return "应用规则"
        case "default": return "默认规则"
        case "claude_process": return "Claude 进程"
        case "pinned": return "Claude 域名置顶"
        case "pinned_resolved": return "解析到 Anthropic 地址"
        case "anthropic_net": return "Anthropic 地址段"
        case "opaque_tls": return "认不出的加密连接"
        case "port443_timeout": return "443 端口首包超时"
        case "no_sniff": return "认不出域名"
        case "exit_fallback": return "出口不可用，回退主代理"
        case "udp_fallback": return "出口不转 UDP，回退主代理"
        case "udp_unsupported": return "UDP 不可用"
        case "block_udp443": return "拦截 UDP 443"
        case "gate_closed": return "闸门关着"
        case "no_mapping": return "假地址已过期"
        case "bad_dst": return "保留或本机地址"
        default: return r
        }
    }
    static let nlFailed = "没接通"
    static let nlClaudeTag = "Claude"
    static func nlCountBadge(_ label: String, _ n: Int64) -> String { "\(label) \(n)" }
    static let nlAppUnknown = "未识别的程序"
    static let nlAppUnknownRejected = "判定前就拒了（未识别）"
    static func nlAppLine(_ conns: Int64, failed: Int64) -> String { failed > 0 ? "\(conns) 条连接，\(failed) 条没接通" : "\(conns) 条连接" }
    static func nlDomainCount(_ n: Int64) -> String { "\(n) 次" }

    // Claude 域名页
    static let ctHeroNone = "还没有 Claude 的连接记录"
    static let ctHeroOK = "Claude 全部走代理"
    static func ctHeroDirect(_ n: Int64) -> String { "有 \(n) 条 Claude 连接是直连的" }
    static let ctPrograms = "Claude 的程序"
    static let ctDomains = "本次记录里 Claude 访问过的域名"
    static let ctDomainsNote = "包括内置的 Claude 域名；只在后台服务的内存里，清空或重启后台服务就没了。直连的会标黄，应当一条都没有。"
    static let ctSaved = "一直保存的：不在内置 Claude 域名之下的域名"
    static let ctNoDomains = "还没有记录：先开始记录，再用一下 Claude Code 或 Claude 桌面版"
    static func ctSavedLine(_ count: Int64, last: String) -> String { "\(count) 次 · 最近 \(last)" }
}

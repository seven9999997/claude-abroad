// Claude 出国的 Mac 应用入口（M5-7）：菜单栏图标和主窗口。所有判断在 abroadd 里，应用只是接口的一个客户端（v2.5 决定 1）。
// 只用 Command Line Tools 构建：不用 SwiftUI 的宏（@State、@Entry、#Preview、@Observable），状态用 ObservableObject。
// 走查清单见 docs/m5-walkthrough.md。
import AbroadKit
import AppKit
import SwiftUI

@main
struct ClaudeAbroadApp: App {
    private static let client = APIClient(transport: UnixTransport.fromEnvironment())
    /// 各页面共用一个确认框（同一时间只有一个）和一个通知者。
    @MainActor private static let flow = ConfirmFlow(client: client)
    @MainActor private static let notifier = SystemServices.makeNotifier()
    /// B0：各页面共用一个“经系统密码框执行”的确认框；全应用唯一的提权实现在这里构造一次。
    @MainActor private static let privileged = PrivilegedSession(client: client, runner: PrivilegedRunner(), closesOnSuccess: true)
    private static let auth = PrivilegedAuthorizer()
    /// 阶段 B（v0.71c）：应用包里的安装文件（版本号来自 Info.plist，目录是应用包内的固定位置）。
    private static let payload = PayloadInfo.from(info: Bundle.main.infoDictionary ?? [:], resourcePath: Bundle.main.resourcePath)
    @StateObject private var model = StatusModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, notifier: ClaudeAbroadApp.notifier, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var setup = SetupModel(client: ClaudeAbroadApp.client)
    @StateObject private var main = MainProxyModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, notifier: ClaudeAbroadApp.notifier, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var exits = ExitsModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var apps = AppsModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var env = EnvModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var region = RegionModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var accounts = CCAccountsModel(client: ClaudeAbroadApp.client, privileged: ClaudeAbroadApp.privileged, openTerminal: TerminalLauncher.open, caibaoProbe: { Caibao.status() })
    @StateObject private var engines = EnginesModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var netlog = NetLogModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var claudeTraffic = ClaudeTrafficModel(client: ClaudeAbroadApp.client, authorizer: ClaudeAbroadApp.auth, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var service = ServiceInstallModel(client: ClaudeAbroadApp.client, payload: ClaudeAbroadApp.payload, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var settings = SettingsModel(client: ClaudeAbroadApp.client, preference: ClaudeAbroadApp.notifier.preference, authorizer: ClaudeAbroadApp.auth, privileged: ClaudeAbroadApp.privileged)
    @StateObject private var diagnostics = DiagnosticsExportModel(client: ClaudeAbroadApp.client, saver: SavePanelDiagnosticsSaver())
    /// 菜单栏图标旁边的上海时间（开关存在系统的用户偏好里）。
    @StateObject private var clock = MenuBarClock(store: PreferenceBool.menuBarShanghai())
    /// 开机时自动打开（系统登录项；第一次启动时默认打开一次）。
    @StateObject private var loginItem = LoginItemModel(service: SystemLoginItem(), defaulted: PreferenceBool.loginItemDefaulted())
    /// 主窗口的纯界面状态（侧边栏选中项），不进业务模型。
    @StateObject private var ui = WindowUIState()

    var body: some Scene {
        // 主窗口放在第一个：启动时自动打开（第一级走查 L1-01）。只放在菜单栏时，刘海屏上图标可能被挡住，打开后什么都看不到。
        Window(L10n.appName, id: "main") {
            MainWindow(ui: ui, status: model, setup: setup, main: main, exits: exits, apps: apps, env: env, region: region, accounts: accounts, engines: engines, netlog: netlog, claudeTraffic: claudeTraffic, flow: ClaudeAbroadApp.flow, privileged: ClaudeAbroadApp.privileged, service: service)
                .frame(minWidth: 820, idealWidth: 980, minHeight: 580, idealHeight: 680)
                .tint(Palette.accent)
                .task {
                    model.start()
                    NSApplication.shared.activate(ignoringOtherApps: true) // 从终端启动时切到前台
                }
        }
        MenuBarExtra {
            MenuContent(model: model, clock: clock)
        } label: {
            HStack(spacing: 4) {
                Image(systemName: model.phase.symbol)
                    .accessibilityLabel(Text(L10n.titleLine(model.phase.title)))
                if let t = clock.text {
                    Text(t)
                }
            }
            .task {
                model.start()
                clock.start()
                loginItem.applyDefault()
            }
        }
        Settings {
            SettingsView(model: settings, loginItem: loginItem, env: settings.env, diagnostics: diagnostics, privileged: ClaudeAbroadApp.privileged, service: service)
        }
    }
}

/// 主窗口：引导没完成时显示引导（完成与否由后台的进度接口决定），之后是侧边栏导航和各页面（原型 ui/design/index.html）。
struct MainWindow: View {
    @ObservedObject var ui: WindowUIState
    @ObservedObject var status: StatusModel
    @ObservedObject var setup: SetupModel
    @ObservedObject var main: MainProxyModel
    let exits: ExitsModel
    let apps: AppsModel
    let env: EnvModel
    let region: RegionModel
    let accounts: CCAccountsModel
    let engines: EnginesModel
    let netlog: NetLogModel
    let claudeTraffic: ClaudeTrafficModel
    @ObservedObject var flow: ConfirmFlow
    @ObservedObject var privileged: PrivilegedSession
    @ObservedObject var service: ServiceInstallModel

    var body: some View {
        content
            .task { await service.refresh() }
            .onChange(of: status.reachable) { _, now in
                Task {
                    await service.refresh()
                    // 重开应用时后台还没答上来，引导进度没读到，会一直停在安装引导：连上后再读一次（2026-12-08）
                    if now { await setup.refresh() }
                }
            }
            // 启用、停用、回国、忙不忙变了就重新判断能不能升级（以前只在连上时判断一次，停用后还显示“已启用时不能升级”，2026-12-08）
            .onChange(of: status.status?.state) { _, _ in Task { await service.refresh() } }
            .onChange(of: status.daemonBusy) { _, _ in Task { await service.refresh() } }
            .sheet(isPresented: Binding(get: { flow.isActive }, set: { if !$0, flow.isActive { flow.cancel() } })) {
                ConfirmSheet(flow: flow)
            }
            .sheet(isPresented: Binding(get: { privileged.request?.host == .main },
                                        set: { if !$0, privileged.phase != .running { Task { await privileged.userClosed() } } })) {
                PrivilegedSheet(session: privileged)
            }
    }

    @ViewBuilder private var content: some View {
        if setup.shouldShow && setup.step != .done {
            SetupView(setup: setup, main: main, status: status, service: service, accounts: accounts)
                .safeAreaInset(edge: .top) { completedBar } // 引导页没有分栏，和以前一样
        } else {
            NavigationSplitView {
                sidebar
            } detail: {
                // 顶上的提示条只放在右边的内容区：挂在整个分栏上时，半透明的侧边栏会延伸到提示条下面，盖住第一项（2026-12-08）
                // 普通的上下排列：用 safeAreaInset 挂在分栏的内容区上会打乱标题栏的安全区，页面和侧边栏被顶到标题栏底下（2026-12-08）
                VStack(spacing: 0) {
                    upgradeBar
                    completedBar
                    detail(ui.selection ?? .overview)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
        }
    }

    /// 阶段 B：后台服务可以（或要）升级。
    @ViewBuilder private var upgradeBar: some View {
        if service.showsUpgrade {
            HStack(spacing: 10) {
                IconBadge(symbol: "arrow.up.circle", tone: .attention, size: 26)
                // 文字占满按钮左边的宽度、最多 3 行：以前旁边放着 Spacer，长文字被挤成一个字一行，提示条比窗口还高，
                // 整个窗口的内容被顶上去（停用后文字变长时出现，2026-12-08）
                Text(service.text)
                    .font(.callout)
                    .lineLimit(3)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .layoutPriority(1)
                Button(L10n.serviceUpgradeButton) { Task { await service.userTappedUpgrade() } }
                    .buttonStyle(SecondaryButtonStyle(compact: true, tone: .attention))
                    .disabled(!service.upgradeEnabled)
                    .fixedSize()
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 9)
            .background(Palette.box.overlay(Palette.toneSoft(.attention)))
            .overlay(alignment: .bottom) { Rectangle().fill(Palette.toneLine(.attention)).frame(height: 1) }
        }
    }

    /// 确认框、提权操作成功后的提示（自动关了结果框）。
    @ViewBuilder private var completedBar: some View {
        if let note = flow.completedNote {
            CompletedBar(text: note) { flow.dismissCompletedNote() }
        } else if privileged.request == nil, let note = privileged.completedNote {
            CompletedBar(text: note) { privileged.dismissCompletedNote() }
        }
    }

    /// 半透明侧边栏：分组导航（方向键、Tab 可以操作），底部是当前状态卡片。
    private var sidebar: some View {
        List(selection: $ui.selection) {
            ForEach(SidebarItem.groups, id: \.title) { group in
                Section {
                    ForEach(group.items) { item in
                        Label {
                            Text(item.title)
                                .font(.system(size: 13, weight: ui.selection == item ? .semibold : .regular))
                        } icon: {
                            Image(systemName: item.symbol)
                                .foregroundStyle(Palette.accent)
                        }
                        .padding(.vertical, 2)
                        .tag(item)
                    }
                } header: {
                    Text(group.title)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
            }
        }
        .listStyle(.sidebar)
        .navigationSplitViewColumnWidth(min: 196, ideal: 216, max: 260)
        .safeAreaInset(edge: .bottom) { sidebarStatus }
    }

    private var sidebarStatus: some View {
        let tone = status.phase.tone
        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                ZStack {
                    Circle().fill(Palette.toneSoft(tone)).frame(width: 14, height: 14)
                    Circle().fill(Palette.tone(tone)).frame(width: 7, height: 7)
                }
                Text(status.phase.title)
                    .font(.system(size: 12, weight: .semibold))
                Spacer(minLength: 4)
                Image(systemName: status.phase.symbol)
                    .font(.system(size: 11))
                    .foregroundStyle(Palette.tone(tone))
                    .accessibilityHidden(true)
            }
            .accessibilityElement(children: .combine)
            HStack(spacing: 6) {
                Circle()
                    .fill(status.reachable ? Palette.tone(.pass) : Palette.tone(.blocked))
                    .frame(width: 5, height: 5)
                Text(status.reachable ? L10n.backendRunning : (status.connectionText ?? L10n.backendDown))
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
        }
        .padding(10)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(Palette.boxElevated)
                .shadow(color: Palette.cardShadow, radius: 4, x: 0, y: 1)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(Palette.boxLine, lineWidth: 1)
        )
        .padding(.horizontal, 10)
        .padding(.bottom, 10)
        .padding(.top, 4)
    }

    @ViewBuilder private func detail(_ item: SidebarItem) -> some View {
        Group {
            switch item {
            case .overview: HomeView(model: status)
            case .mainProxy: MainProxyPage(model: main, progress: L10n.borrowStep(status.borrowStep), refreshKey: status.nodeRefreshKey)
            case .exits: ExitsPage(model: exits)
            case .apps: AppsPage(model: apps)
            case .env: EnvPage(model: env)
            case .region: RegionPage(model: region)
            case .accounts: AccountsPage(model: accounts)
            case .engines: EnginesPage(model: engines)
            case .netlog: NetLogPage(model: netlog)
            case .claudeTraffic: ClaudeTrafficPage(model: claudeTraffic)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Palette.window)
        .navigationTitle(item.title)
        .toolbar {
            ToolbarItem(placement: .automatic) {
                StatusBadge(tone: status.phase.tone, text: status.phase.title, large: true)
            }
        }
    }
}

/// 窗口顶上的“已完成”提示条（确认流程和提权操作成功后共用）。
struct CompletedBar: View {
    let text: String
    let onClose: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            IconBadge(symbol: "checkmark.circle.fill", tone: .success, size: 26)
            Text(text)
                .font(.callout)
                .lineLimit(3)
                .frame(maxWidth: .infinity, alignment: .leading)
                .layoutPriority(1)
            Button(L10n.close, action: onClose)
                .buttonStyle(SecondaryButtonStyle(compact: true))
                .fixedSize()
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 9)
        .background(Palette.box.overlay(Palette.toneSoft(.success)))
        .overlay(alignment: .bottom) { Rectangle().fill(Palette.toneLine(.success)).frame(height: 1) }
    }
}

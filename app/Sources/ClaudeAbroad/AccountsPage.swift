// Claude Code 账号（设计 10.5）：顶部说明和“添加账号”，每个账号一张卡片（名字、备注、登录状态、数据目录、启动命令、别名、
// 套在别的工具前面的写法），添加用弹出框，删除先确认（只删记录、不删数据目录）。文字都来自 L10n，颜色只从 Palette 取。
import AbroadKit
import AppKit
import SwiftUI

struct AccountsPage: View {
    @ObservedObject var model: CCAccountsModel

    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                intro
                CaibaoSection(model: model)
                if let info = model.info {
                    CardSection(nil) {
                        CardRow {
                            IconBadge(symbol: "checkmark.circle.fill", tone: .success, size: 26)
                            Text(info).font(.callout).fixedSize(horizontal: false, vertical: true)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            Button(L10n.close) { model.dismissInfo() }
                                .buttonStyle(SecondaryButtonStyle(compact: true))
                        }
                    }
                }
                ForEach(model.rows) { row in card(row) }
                Text(L10n.ccEnvHint)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 6)
            }
            .toolbar { Button(L10n.ccAdd) { model.startAdd() } }
        }
        .modifier(PageChrome(model: model))
        .sheet(isPresented: $model.adding) { AddAccountSheet(model: model) }
        .sheet(isPresented: $model.caibaoInstalling) { CaibaoInstallSheet(model: model) }
        .sheet(isPresented: Binding(get: { model.editingNote != nil }, set: { if !$0 { model.editingNote = nil } })) {
            NoteSheet(model: model)
        }
        .sheet(isPresented: Binding(get: { model.editingCommand != nil }, set: { if !$0 { model.editingCommand = nil } })) {
            CommandSheet(model: model)
        }
        .alert(model.removing.map { L10n.ccRemoveTitle($0.name) } ?? "",
               isPresented: Binding(get: { model.removing != nil }, set: { if !$0 { model.removing = nil } })) {
            Button(L10n.ccRemove, role: .destructive) { model.confirmRemove() }
            Button(L10n.ccCancel, role: .cancel) { model.removing = nil }
        } message: {
            Text(model.removing.map { L10n.ccRemoveDetail($0.dir) } ?? "")
        }
        .task { await model.load() }
    }

    /// 总览卡片（2026-12-02 改版）：几个账号、几个已登录、几个经 caibao；右边是“添加账号”。
    private var intro: some View {
        let n = model.rows.count
        let logged = model.rows.filter { $0.email != nil }.count
        let viaCaibao = model.rows.filter(\.viaCaibao).count
        return HeroCard(
            tone: logged == n ? .pass : .checking,
            symbol: "person.2.fill",
            fraction: n == 0 ? 1 : Double(logged) / Double(n),
            title: L10n.ccHeroTitle(n),
            subtitle: L10n.ccIntro,
            stats: [
                HeroStat(label: L10n.ccStatAccounts, value: "\(n)", tone: .pass),
                HeroStat(label: L10n.ccStatLoggedIn, value: "\(logged)", tone: .pass),
                HeroStat(label: L10n.ccStatNotLoggedIn, value: "\(n - logged)", tone: .checking),
                HeroStat(label: L10n.ccStatViaCaibao, value: "\(viaCaibao)", tone: .pass),
            ]
        ) {
            Button { model.startAdd() } label: { Label(L10n.ccAdd, systemImage: "plus") }
                .buttonStyle(PrimaryButtonStyle())
        }
    }

    private func card(_ row: CCAccountRow) -> some View {
        let a = row.account
        return CardSection(nil) {
            CardRow(verticalPadding: 14) {
                ZStack {
                    Circle().fill(a.isDefault ? Palette.graySoft : Palette.accentSoft)
                    Circle().strokeBorder(a.isDefault ? Palette.grayLine : Palette.accentLine, lineWidth: 1)
                    Text(String(a.name.prefix(1)).uppercased())
                        .font(.system(size: 15, weight: .bold, design: .rounded))
                        .foregroundStyle(a.isDefault ? Palette.gray : Palette.accent)
                }
                .frame(width: 36, height: 36)
                .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 7) {
                        Text(a.name).font(.system(size: 14, weight: .semibold))
                        if a.isDefault { InfoPill(text: L10n.ccDefaultBadge) }
                        if row.viaCaibao { StatusBadge(tone: .pass, text: L10n.ccViaCaibaoOn) }
                    }
                    Text(a.isDefault ? L10n.ccDefaultNote : (a.note ?? ""))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if let e = row.email {
                    StatusBadge(tone: .pass, text: L10n.ccLoggedIn(e))
                } else {
                    StatusBadge(tone: .local, text: L10n.ccNotLoggedIn)
                }
                Button { Task { await model.openInTerminal(row, run: true) } } label: {
                    Label(L10n.ccOpenTerminal, systemImage: "terminal")
                }
                .buttonStyle(PrimaryButtonStyle(compact: true))
                .help(row.command)
                Menu {
                    Button(L10n.ccOpenShellOnly) { Task { await model.openInTerminal(row, run: false) } }
                    Button(L10n.ccEditCommand) { model.startCommand(a) }
                    Divider()
                    if !a.isDefault { Button(L10n.ccEditNote) { model.startNote(a) } }
                    Button(L10n.ccShowInFinder) { reveal(row.configDir) }
                    if !a.isDefault {
                        Divider()
                        Button(L10n.ccRemove, role: .destructive) { model.removing = a }
                    }
                } label: {
                    Image(systemName: "ellipsis.circle").font(.system(size: 15))
                }
                .menuStyle(.borderlessButton)
                .menuIndicator(.hidden)
                .fixedSize()
            }
            RowSeparator()
            VStack(alignment: .leading, spacing: 10) {
                field(L10n.ccDataDir) {
                    Text(model.display(row.configDir))
                        .font(.system(size: 12, design: .monospaced))
                        .textSelection(.enabled)
                        .foregroundStyle(.secondary)
                }
                field(L10n.ccRunsCommand) {
                    HStack(spacing: 8) {
                        Text(row.command)
                            .font(.system(size: 12, weight: .medium, design: .monospaced))
                            .textSelection(.enabled)
                        Button(L10n.ccEditCommand) { model.startCommand(a) }
                            .buttonStyle(.link)
                            .font(.caption)
                    }
                }
                field(L10n.ccViaCaibao) {
                    HStack(spacing: 8) {
                        Toggle(L10n.ccViaCaibao, isOn: Binding(get: { row.viaCaibao }, set: { model.setViaCaibao(row, $0) }))
                            .toggleStyle(.switch)
                            .controlSize(.small)
                            .labelsHidden()
                            .disabled(!row.viaCaibao && !row.legacyFallback && !model.caibao.installed)
                        Text(model.caibao.installed || row.viaCaibao ? L10n.ccViaCaibaoHelp : L10n.ccViaCaibaoNeedsInstall)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                if row.legacyFallback {
                    ToneNote(tone: .attention, text: L10n.ccLegacyFallback)
                } else if row.viaCaibao && !model.caibao.agentUp {
                    ToneNote(tone: .attention, text: L10n.ccViaCaibaoAgentDown)
                }
                if row.email == nil {
                    ToneNote(tone: .attention, text: L10n.ccLoginHint)
                }
                Button { model.toggleExpanded(row.id) } label: {
                    HStack(spacing: 5) {
                        Image(systemName: model.expanded.contains(row.id) ? "chevron.down" : "chevron.right")
                            .font(.system(size: 10, weight: .semibold))
                            .frame(width: 10)
                        Text(L10n.ccCLIUsage).font(.system(size: 12, weight: .medium))
                    }
                    .foregroundStyle(.secondary)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                if model.expanded.contains(row.id) {
                    field(L10n.ccLaunch) { CodeBlock(text: row.launch) }
                    if let alias = row.alias { field(L10n.ccAlias) { CodeBlock(text: alias) } }
                    field(L10n.ccWrap) { CodeBlock(text: row.wrap) }
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 10)
            .padding(.bottom, 14)
        }
    }

    private func field<C: View>(_ title: String, @ViewBuilder _ content: () -> C) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(.secondary)
                .frame(width: 118, alignment: .leading)
            content().frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func reveal(_ path: String) {
        // 目录不在时访达什么也不做（这里不碰文件，源码规则只许 Transport.swift 看文件）。
        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
    }
}

/// 添加账号的弹出框。
private struct AddAccountSheet: View {
    @ObservedObject var model: CCAccountsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SheetHeader(title: L10n.ccAddTitle, symbol: "plus")
            formRow(L10n.ccName, help: L10n.ccNameHelp) {
                StyledTextField(placeholder: L10n.ccNamePlaceholder, text: $model.formName)
            }
            formRow(L10n.ccNote, help: nil) {
                StyledTextField(placeholder: L10n.ccNotePlaceholder, text: $model.formNote)
            }
            formRow(L10n.ccDir, help: L10n.ccDirHelp) {
                HStack(spacing: 8) {
                    StyledTextField(placeholder: model.formDirPlaceholder, text: $model.formDir, monospaced: true, tabFill: model.formDirSuggestion)
                    Button(L10n.ccChooseDir) { chooseDir() }
                        .buttonStyle(SecondaryButtonStyle(compact: true))
                }
            }
            formRow(L10n.ccCopyFrom, help: L10n.ccCopyHelp) {
                Picker(L10n.ccCopyFrom, selection: $model.formCopyFrom) {
                    Text(L10n.ccCopyNone).tag("")
                    ForEach(model.copySources) { a in Text(L10n.ccCopyFromAccount(a.name)).tag(a.name) }
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .fixedSize()
            }
            if let e = model.formError {
                ErrorBlock(text: ErrorText(raw: e))
            }
            SheetFooter {
                Spacer()
                Button(L10n.ccCancel) { model.adding = false }
                    .buttonStyle(SecondaryButtonStyle())
                    .keyboardShortcut(.cancelAction)
                Button(L10n.ccCreate) { model.submitAdd() }
                    .buttonStyle(PrimaryButtonStyle())
                    .keyboardShortcut(.defaultAction)
                    .disabled(model.formName.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
        .padding(22)
        .frame(width: 520)
        .background(Palette.window)
    }

    private func formRow<C: View>(_ title: String, help: String?, @ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(title).font(.system(size: 12, weight: .semibold))
            content()
            if let help {
                Text(help)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineSpacing(1.5)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private func chooseDir() {
        let p = NSOpenPanel()
        p.canChooseDirectories = true
        p.canChooseFiles = false
        p.canCreateDirectories = true
        p.allowsMultipleSelection = false
        p.directoryURL = URL(fileURLWithPath: NSHomeDirectory())
        if p.runModal() == .OK, let url = p.url { model.formDir = url.path }
    }
}

/// 改备注的弹出框。
private struct NoteSheet: View {
    @ObservedObject var model: CCAccountsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SheetHeader(title: L10n.ccEditNote + "：" + (model.editingNote?.name ?? ""), symbol: "pencil")
            StyledTextField(placeholder: L10n.ccNotePlaceholder, text: $model.noteDraft)
            SheetFooter {
                Spacer()
                Button(L10n.ccCancel) { model.editingNote = nil }
                    .buttonStyle(SecondaryButtonStyle())
                    .keyboardShortcut(.cancelAction)
                Button(L10n.ccSave) { model.saveNote() }
                    .buttonStyle(PrimaryButtonStyle())
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(22)
        .frame(width: 420)
        .background(Palette.window)
    }
}

/// 改“在终端中打开”时运行的命令。
private struct CommandSheet: View {
    @ObservedObject var model: CCAccountsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SheetHeader(title: L10n.ccCommandTitle + "：" + (model.editingCommand?.name ?? ""), symbol: "terminal")
            StyledTextField(placeholder: CCAccounts.defaultCommand, text: $model.commandDraft, monospaced: true, tabFill: CCAccounts.defaultCommand)
            Text(L10n.ccCommandHelp)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineSpacing(1.5)
                .fixedSize(horizontal: false, vertical: true)
            SheetFooter {
                Spacer()
                Button(L10n.ccCancel) { model.editingCommand = nil }
                    .buttonStyle(SecondaryButtonStyle())
                    .keyboardShortcut(.cancelAction)
                Button(L10n.ccSave) { model.saveCommand() }
                    .buttonStyle(PrimaryButtonStyle())
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(22)
        .frame(width: 480)
        .background(Palette.window)
    }
}

/// caibao 线路（v0.77）：装没装、Agent 在不在，安装或重装入口。账号页和安装引导共用。
struct CaibaoSection: View {
    @ObservedObject var model: CCAccountsModel
    var title: String = L10n.cbTitle
    var subtitle: String = L10n.cbSubtitle

    var body: some View {
        let st = model.caibao
        CardSection(nil) {
            CardRow(verticalPadding: 14) {
                IconBadge(symbol: "point.3.connected.trianglepath.dotted", tone: st.agentUp ? .success : nil, size: 30)
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 7) {
                        Text(title).font(.system(size: 14, weight: .semibold))
                        StatusBadge(tone: !st.installed ? .local : st.agentUp ? .pass : .attention,
                                    text: !st.installed ? L10n.cbNotInstalled : st.agentUp ? L10n.cbAgentUp : L10n.cbAgentDown)
                    }
                    Text(subtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button(L10n.cbRefresh) { model.refreshCaibao() }
                    .buttonStyle(SecondaryButtonStyle(compact: true))
                if st.installed {
                    Button(L10n.cbReinstall) { model.startCaibaoInstall() }
                        .buttonStyle(SecondaryButtonStyle(compact: true))
                } else {
                    Button(L10n.cbInstall) { model.startCaibaoInstall() }
                        .buttonStyle(PrimaryButtonStyle(compact: true))
                }
            }
            if st.installed && !st.agentUp {
                RowSeparator()
                CardRow { ToneNote(tone: .attention, text: L10n.cbAgentDownHint) }
            }
        }
    }
}

/// 安装 caibao 的表单：四样连接信息，提交后在终端里运行 caibao 自己的安装脚本。
struct CaibaoInstallSheet: View {
    @ObservedObject var model: CCAccountsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SheetHeader(title: L10n.cbFormTitle, symbol: "point.3.connected.trianglepath.dotted")
            Text(L10n.cbFormIntro).font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            row(L10n.cbFieldBase) { StyledTextField(placeholder: L10n.cbFieldBasePlaceholder, text: $model.caibaoForm.base, monospaced: true) }
            row(L10n.cbFieldRelay) { StyledTextField(placeholder: L10n.cbFieldRelayPlaceholder, text: $model.caibaoForm.relay, monospaced: true) }
            row(L10n.cbFieldToken) { StyledTextField(placeholder: "", text: $model.caibaoForm.token, secure: true, monospaced: true) }
            row(L10n.cbFieldFingerprint) { StyledTextField(placeholder: "", text: $model.caibaoForm.fingerprint, monospaced: true) }
            Text(L10n.cbFormNotes).font(.caption).foregroundStyle(.secondary).lineSpacing(1.5).fixedSize(horizontal: false, vertical: true)
            ToneNote(tone: .attention, text: L10n.cbTZNote, symbol: "clock")
            if let e = model.caibaoFormError {
                ErrorBlock(text: ErrorText(raw: e))
            }
            SheetFooter {
                Spacer()
                Button(L10n.ccCancel) { model.caibaoInstalling = false }
                    .buttonStyle(SecondaryButtonStyle())
                    .keyboardShortcut(.cancelAction)
                Button(L10n.cbStartInstall) { Task { await model.submitCaibaoInstall() } }
                    .buttonStyle(PrimaryButtonStyle())
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(22)
        .frame(width: 560)
        .background(Palette.window)
    }

    private func row<C: View>(_ title: String, @ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(title).font(.system(size: 12, weight: .semibold))
            content()
        }
    }
}

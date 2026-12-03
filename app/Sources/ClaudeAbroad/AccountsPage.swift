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
                if let cp = model.claudeProxy { fallback(cp) }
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

    /// 总览卡片（2026-12-02 改版）：几个账号、几个已登录、caibao 兜底开没开；右边是“添加账号”。
    private var intro: some View {
        let n = model.rows.count
        let logged = model.rows.filter { $0.email != nil }.count
        let cp = model.claudeProxy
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
                HeroStat(label: L10n.ccStatFallback, value: cp.map(fallbackText) ?? "",
                         tone: cp?.enabled == true ? .pass : .local, numeric: false, dimWhenZero: false),
            ]
        ) {
            Button { model.startAdd() } label: { Label(L10n.ccAdd, systemImage: "plus") }
                .buttonStyle(PrimaryButtonStyle())
        } extra: {
            if model.proxyOverrides {
                ToneNote(tone: .attention, text: L10n.ccFallbackManagedNote)
            }
        }
    }

    private func fallbackText(_ cp: ClaudeProxyState) -> String {
        cp.enabled ? (cp.managed ? L10n.ccFallbackOnAll : L10n.ccFallbackOn) : L10n.ccFallbackOff
    }

    /// 第四道（caibao 兜底）的开关：拨动时先弹确认框，确认、输密码执行后才变；开关显示的永远是后台报告的现状。
    /// v0.75：这里打开只开本机代理端口，哪个账号走它由下面每个账号的“经第四道联网”决定。
    private func fallback(_ cp: ClaudeProxyState) -> some View {
        CardSection(nil) {
            CardRow(verticalPadding: 14) {
                IconBadge(symbol: "lifepreserver", tone: cp.enabled ? .success : nil, size: 30)
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 7) {
                        Text(L10n.ccFallbackTitle).font(.system(size: 14, weight: .semibold))
                        if cp.switchShown {
                            StatusBadge(tone: cp.warn ? .attention : cp.enabled ? .pass : .local, text: fallbackText(cp))
                        }
                    }
                    Text(L10n.ccFallbackSubtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if cp.switchShown {
                    Toggle(L10n.ccFallbackTitle, isOn: Binding(get: { cp.enabled }, set: { on in Task { await model.setClaudeProxy(on) } }))
                        .toggleStyle(.switch)
                        .labelsHidden()
                        .disabled(model.busy)
                }
            }
            RowSeparator()
            VStack(alignment: .leading, spacing: 8) {
                Text(cp.switchShown ? cp.text : L10n.ccFallbackNoSwitch)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
                if cp.switchShown {
                    Text(cp.managed ? L10n.ccFallbackManagedNote : L10n.ccFallbackListenNote)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineSpacing(2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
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
                        if row.viaFallback { StatusBadge(tone: .pass, text: L10n.ccViaFallbackOn) }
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
                field(L10n.ccViaFallback) {
                    HStack(spacing: 8) {
                        Toggle(L10n.ccViaFallback, isOn: Binding(get: { row.viaFallback }, set: { model.setViaFallback(row, $0) }))
                            .toggleStyle(.switch)
                            .controlSize(.small)
                            .labelsHidden()
                        Text(L10n.ccViaFallbackHelp)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                if row.viaFallback, let cp = model.claudeProxy, !cp.enabled {
                    ToneNote(tone: .attention, text: L10n.ccViaFallbackNeedsSwitch)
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

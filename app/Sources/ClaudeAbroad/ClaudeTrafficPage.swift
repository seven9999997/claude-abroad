// Claude 域名（设计 v0.80）：Claude 的连接是否全部走代理、本次记录里 Claude（桌面版、Claude Code）访问过的全部域名和去向，
// 以及一直保存的、不在内置 Claude 域名之下的域名（M6-12）。页面打开时每 3 秒刷新一次。文字都来自 L10n。
import AbroadAPI
import AbroadKit
import SwiftUI

struct ClaudeTrafficPage: View {
    @ObservedObject var model: ClaudeTrafficModel

    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                hero
                if !model.programs.isEmpty {
                    CardSection(L10n.ctPrograms, icon: "sparkles") {
                        ForEach(Array(model.programs.enumerated()), id: \.element.app) { i, a in
                            if i > 0 { RowSeparator() }
                            CardRow {
                                IconBadge(symbol: "sparkles", tone: (a.actions?["direct"] ?? 0) > 0 ? .attention : .pass, size: 28)
                                RowLabel(title: NetLogDisplay.appName(a.app), detail: a.app, bold: true)
                                ActionBadges(actions: a.actions ?? [:], failed: a.failed ?? 0)
                            }
                        }
                    }
                }
                CardSection(L10n.ctDomains, icon: "globe", footer: L10n.ctDomainsNote) {
                    let ds = model.domains
                    if ds.isEmpty {
                        CardRow { Text(L10n.ctNoDomains).foregroundStyle(.secondary) }
                    }
                    ForEach(Array(ds.enumerated()), id: \.element.domain) { i, d in
                        if i > 0 { RowSeparator() }
                        let k = NetLogTargets.key(app: nil, target: d.domain)
                        DomainStatRow(d: d, indent: 16, expanded: model.targets.isOpen(k), records: model.targets.list(k)) {
                            Task { await model.toggleTarget(d.domain) }
                        }
                        .padding(.vertical, 3)
                    }
                }
                savedSection
            }
        }
        .modifier(PageChrome(model: model))
        .task {
            await model.load()
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(3))
                await model.refresh()
            }
        }
    }

    private var hero: some View {
        let s = model.summary
        let c = s?.claude
        let conns = c?.conns ?? 0
        let tone: StatusTone = conns == 0 ? .local : ((c?.direct ?? 0) > 0 ? .attention : .pass)
        let title = conns == 0 ? L10n.ctHeroNone : ((c?.direct ?? 0) > 0 ? L10n.ctHeroDirect(c?.direct ?? 0) : L10n.ctHeroOK)
        let on = s?.status.on ?? false
        return HeroCard(
            tone: tone,
            symbol: "sparkles",
            fraction: conns == 0 ? 1 : Double(c?.proxied ?? 0) / Double(conns),
            title: title,
            subtitle: [c?.verdict, s.map { NetLogDisplay.statusLine($0.status, enabled: $0.enabled) }].compactMap { $0 }.joined(separator: "\n"),
            stats: [
                HeroStat(label: L10n.nlStatProxied, value: "\(c?.proxied ?? 0)", tone: .pass),
                HeroStat(label: L10n.nlStatDirect, value: "\(c?.direct ?? 0)", tone: .attention),
                HeroStat(label: L10n.nlStatBlocked, value: "\(c?.blocked ?? 0)", tone: .blocked),
                HeroStat(label: L10n.nlStatFailed, value: "\(c?.failed ?? 0)", tone: .blocked),
            ]
        ) {
            Group {
                if on {
                    Button(L10n.nlStop) { Task { await model.setRecording(false) } }
                        .buttonStyle(SecondaryButtonStyle())
                } else {
                    HStack(spacing: 8) {
                        Picker(L10n.nlMinutesLabel, selection: $model.minutes) {
                            ForEach(NetLogModel.minuteChoices, id: \.self) { Text(L10n.nlMinutes($0)).tag($0) }
                        }
                        .labelsHidden()
                        .pickerStyle(.menu)
                        .fixedSize()
                        Button(L10n.nlStart) { Task { await model.setRecording(true) } }
                            .buttonStyle(PrimaryButtonStyle())
                    }
                }
            }
            .disabled(model.busy)
        }
    }

    private var savedSection: some View {
        let saved = model.saved
        let ds = saved?.domains ?? []
        return CardSection(L10n.ctSaved, icon: "tray.full", footer: saved?.note) {
            Button(L10n.claudeDomainsClear) { Task { await model.clearSaved() } }
                .buttonStyle(SecondaryButtonStyle(compact: true))
                .disabled(ds.isEmpty)
        } content: {
            if ds.isEmpty {
                CardRow { Text(L10n.claudeDomainsNone).foregroundStyle(.secondary) }
            }
            ForEach(Array(ds.enumerated()), id: \.element.domain) { i, d in
                if i > 0 { RowSeparator() }
                CardRow(verticalPadding: 6) {
                    Text(d.domain)
                        .font(.system(size: 12, design: .monospaced))
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Text(L10n.ctSavedLine(d.count, last: NetLogDisplay.date(d.last).map { $0.formatted(date: .abbreviated, time: .shortened) } ?? d.last))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
    }
}

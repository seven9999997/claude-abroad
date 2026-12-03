// 引擎与虚拟机（原型 ui/design/index.html 的 pageEngines，只读）：虚拟机一个分组（管理状态、版本、内核、运行时间），引擎一个分组。
import AbroadKit
import SwiftUI

struct EnginesPage: View {
    @ObservedObject var model: EnginesModel
    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                hero
                CardSection(L10n.vmSection, icon: "desktopcomputer") {
                    if let m = model.view?.vmManager {
                        CardRow {
                            IconBadge(symbol: "desktopcomputer", tone: vmTone(m.phase), size: 32)
                            RowLabel(title: L10n.vmManagerLine(m.phase, m.restarts))
                            StatusBadge(tone: vmTone(m.phase), text: L10n.vmPhaseName(m.phase))
                        }
                        if m.borrowed == true {
                            RowSeparator()
                            CardRow { ToneNote(tone: .attention, text: L10n.vmBorrowed, symbol: "clock") }
                        }
                        if let e = m.lastError, !e.isEmpty {
                            RowSeparator()
                            CardRow(alignment: .top) {
                                RowLabel(title: L10n.vmLastError, bold: true)
                                Text(e)
                                    .font(.callout)
                                    .foregroundStyle(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        RowSeparator()
                    }
                    if let t = model.vmText {
                        CardRow {
                            IconBadge(symbol: "bolt.slash", tone: .local, size: 28)
                            Text(t).foregroundStyle(.secondary)
                        }
                    } else if let v = model.view {
                        CardRow {
                            RowLabel(title: L10n.vmVersion)
                            Text(v.version ?? "")
                                .font(.system(size: 12, design: .monospaced))
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                        }
                        RowSeparator()
                        CardRow {
                            RowLabel(title: L10n.vmKernel)
                            Text(v.kernel ?? "")
                                .font(.system(size: 12, design: .monospaced))
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                        }
                        RowSeparator()
                        CardRow {
                            RowLabel(title: L10n.vmUptime)
                            InfoPill(text: L10n.duration(v.uptimeS ?? 0), monospaced: true)
                        }
                        if v.bootChanged {
                            RowSeparator()
                            CardRow { ToneNote(tone: .attention, text: L10n.vmBootChanged, symbol: "arrow.clockwise") }
                        }
                    }
                }
                if model.vmText == nil, let engines = model.view?.engines, !engines.isEmpty {
                    CardSection(L10n.enginesSection, icon: "cpu") {
                        ForEach(Array(engines.enumerated()), id: \.element.name) { i, e in
                            if i > 0 { RowSeparator() }
                            CardRow {
                                IconBadge(symbol: "cpu", tone: engineTone(e.state), size: 30)
                                RowLabel(title: e.name, detail: L10n.engineLine(e.name, e.state, e.restarts))
                                StatusBadge(tone: engineTone(e.state), text: e.state)
                            }
                        }
                    }
                }
            }
        }
        .task { await model.load() }
    }

    /// 总览卡片（2026-12-02 改版）：虚拟机状态，下面是引擎、运行时间、重新启动和失败次数。
    private var hero: some View {
        let v = model.view
        let m = v?.vmManager
        let engines = v?.engines ?? []
        let running = engines.filter { engineTone($0.state) == .pass }.count
        // 有管理状态时按它（回国后“不需要”不是故障）；没有时看虚拟机能不能连上。
        let tone: StatusTone = m.map { vmTone($0.phase) } ?? (v?.reachable == true ? .pass : .local)
        let title = m.map { L10n.egHeroTitle(L10n.vmPhaseName($0.phase)) } ?? (model.vmText ?? L10n.egHeroTitle(L10n.vmPhaseName("running")))
        let subtitle = model.vmText != nil ? (m == nil ? nil : model.vmText)
            : [v?.version, v?.kernel].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: "  ·  ")
        return HeroCard(
            tone: tone,
            symbol: "desktopcomputer",
            fraction: engines.isEmpty ? 1 : Double(running) / Double(engines.count),
            title: title,
            subtitle: (subtitle ?? "").isEmpty ? nil : subtitle,
            stats: model.vmText != nil ? [] : [
                HeroStat(label: L10n.egStatEngines, value: "\(running)/\(engines.count)", tone: .pass),
                HeroStat(label: L10n.egStatUptime, value: v?.uptimeS.map { L10n.duration($0) } ?? "", tone: .local, numeric: false, dimWhenZero: false),
                HeroStat(label: L10n.egStatRestarts, value: "\(m?.restarts ?? 0)", tone: .checking),
                HeroStat(label: L10n.egStatFailures, value: "\(m?.failures ?? 0)", tone: .blocked),
            ]
        )
    }

    private func vmTone(_ phase: String) -> StatusTone {
        switch phase {
        case "running": return .pass
        case "starting", "stopping", "backoff": return .checking
        case "unhealthy", "failed", "stuck": return .blocked
        default: return .local
        }
    }

    private func engineTone(_ state: String) -> StatusTone {
        let s = state.lowercased()
        if s.contains("run") || s == "up" || s == "ok" { return .pass }
        if s.contains("start") || s.contains("wait") { return .checking }
        if s.contains("fail") || s.contains("err") || s.contains("down") { return .blocked }
        return .local
    }
}

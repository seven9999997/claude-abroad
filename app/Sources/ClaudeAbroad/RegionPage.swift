// 地区（原型 ui/design/index.html 的 pageRegion）：分组表单——当前锁定的地区和来源、待还原的项、手动指定（时区、语言）和跟随出口。
import AbroadKit
import SwiftUI

struct RegionPage: View {
    @ObservedObject var model: RegionModel
    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                hero
                if !model.pending.isEmpty {
                    CardSection(L10n.regionPending, icon: "clock.arrow.circlepath") {
                        ForEach(Array(model.pending.enumerated()), id: \.offset) { i, p in
                            if i > 0 { RowSeparator() }
                            CardRow {
                                IconBadge(symbol: "clock.arrow.circlepath", tone: .attention, size: 26)
                                Text(p)
                            }
                        }
                    }
                }
                CardSection(L10n.regionManualSection, icon: "slider.horizontal.3") {
                    CardRow {
                        fieldLabel(L10n.regionTimezone)
                        StyledTextField(placeholder: L10n.regionTimezone, text: $model.formTimezone, monospaced: true)
                    }
                    RowSeparator()
                    CardRow {
                        fieldLabel(L10n.regionLang)
                        StyledTextField(placeholder: L10n.regionLang, text: $model.formLang, monospaced: true)
                    }
                    RowSeparator()
                    CardRow {
                        if model.switched {
                            ToneNote(tone: .success, text: L10n.regionSwitched, symbol: "checkmark.circle")
                        }
                        Spacer()
                        Button { Task { await model.followExit() } } label: {
                            Label(L10n.regionFollowExit, systemImage: "location")
                        }
                        .buttonStyle(SecondaryButtonStyle())

                        Button { Task { await model.setManual() } } label: {
                            Label(L10n.regionSet, systemImage: "checkmark")
                        }
                        .buttonStyle(PrimaryButtonStyle())
                    }
                    .disabled(model.busy)
                }
            }
        }
        .modifier(PageChrome(model: model))
        .task { await model.load() }
    }

    /// 总览卡片（2026-12-02 改版）：锁定的时区、语言、地区格式和来源；有待还原的项时标黄。
    private var hero: some View {
        let t = model.region?.target
        let pending = model.pending.count
        let tone: StatusTone = pending > 0 ? .checking : (t == nil ? .local : .pass)
        let subtitle: String? = t.map { t in
            [t.source == "exit" ? L10n.rgHeroDetailExit : L10n.rgHeroDetailManual, pending > 0 ? L10n.rgHeroPending(pending) : nil]
                .compactMap { $0 }.joined(separator: "  ·  ")
        } ?? (pending > 0 ? L10n.rgHeroPending(pending) : nil)
        return HeroCard(
            tone: tone,
            symbol: t == nil ? "globe" : "globe.americas.fill",
            title: t?.timezone ?? L10n.regionNone,
            subtitle: subtitle,
            stats: t == nil ? [] : [
                HeroStat(label: L10n.rgStatTimezone, value: t?.timezone ?? "", tone: .pass, numeric: false),
                HeroStat(label: L10n.rgStatLang, value: t?.lang ?? "", tone: .pass, numeric: false),
                HeroStat(label: L10n.rgStatLocale, value: t?.locale ?? "", tone: .pass, numeric: false),
                HeroStat(label: L10n.rgStatPending, value: "\(pending)", tone: .checking),
            ]
        )
    }

    private func fieldLabel(_ t: String) -> some View {
        Text(t)
            .font(.system(size: 13, weight: .medium))
            .foregroundStyle(.secondary)
            .frame(width: 190, alignment: .leading)
    }
}

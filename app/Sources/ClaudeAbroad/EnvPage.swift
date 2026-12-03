// 环境检测（2026-12-02 改版）：最上面是总览卡片（环形比例、一句话结论、上次检测时间、四种结果的计数），
// 下面是硬性项、警告项两个分组（每行一个状态图标，结果文字和名称同一行，处理办法单独成块，不通过的行整行淡红底；
// 硬性项右边是锁，警告项右边是开关），再下面是历史时间线和设备体检。颜色只从 Palette 取，状态都同时带图形或文字。
import AbroadKit
import SwiftUI

struct EnvPage: View {
    @ObservedObject var model: EnvModel
    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                hero
                if model.hardRows.isEmpty && model.warnRows.isEmpty {
                    CardSection(nil) {
                        CardRow(verticalPadding: 14) {
                            IconBadge(symbol: "list.bullet.clipboard", size: 30)
                            Text(L10n.envEmptyItems).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                        }
                    }
                } else {
                    itemSection(L10n.envHard, icon: "checkmark.shield.fill", footer: L10n.envHardFooter, list: model.hardRows)
                    itemSection(L10n.envWarn, icon: "exclamationmark.triangle", footer: L10n.envWarnFooter, list: model.warnRows)
                }
                historySection
                deviceSection
            }
            .toolbar { Button(L10n.envRerun) { Task { await model.rerun() } }.disabled(model.busy) }
        }
        .modifier(PageChrome(model: model))
        .task { await model.load() }
    }

    // MARK: 总览

    private struct Summary {
        var pass = 0, fail = 0, unknown = 0, skipped = 0
        var hardPass = 0, hardTotal = 0, hardFail = 0, warnOpen = 0
        var total: Int { pass + fail + unknown + skipped }
    }

    private var summary: Summary {
        var s = Summary()
        for r in model.hardRows + model.warnRows {
            switch r.result {
            case "pass": s.pass += 1
            case "fail": s.fail += 1
            case "skipped": s.skipped += 1
            default: s.unknown += 1
            }
            if r.hard {
                s.hardTotal += 1
                if r.result == "pass" { s.hardPass += 1 }
                if r.result == "fail" { s.hardFail += 1 }
            } else if r.result != "pass" && r.result != "skipped" {
                s.warnOpen += 1
            }
        }
        return s
    }

    private var hero: some View {
        let s = summary
        let never = s.total == 0
        let tone: StatusTone = never ? .local : (s.hardFail > 0 ? .blocked : (s.unknown > 0 || s.fail > 0 ? .checking : .pass))
        let title: String = never ? L10n.envHeroNever
            : s.hardFail > 0 ? L10n.envHeroFail(s.hardFail)
            : s.unknown > 0 ? L10n.envHeroUnknown(s.unknown)
            : s.warnOpen > 0 ? L10n.envHeroWarn(s.warnOpen)
            : L10n.envHeroPass
        let subtitle: String = never ? L10n.envHeroNeverDetail
            : [model.lastAt.isEmpty ? nil : L10n.envLastRun(L10n.envTime(model.lastAt)), L10n.envHardPassed(s.hardPass, s.hardTotal)]
                .compactMap { $0 }.joined(separator: "  ·  ")
        let counted = s.total - s.skipped
        let fraction = never ? 0 : (counted == 0 ? 1 : Double(s.pass) / Double(counted))
        return VStack(spacing: 0) {
            HStack(spacing: 18) {
                ScoreRing(tone: tone, fraction: fraction, symbol: never ? "questionmark" : StatusMark.symbol(tone), label: title)
                VStack(alignment: .leading, spacing: 5) {
                    Text(title)
                        .font(.system(size: 19, weight: .semibold))
                        .fixedSize(horizontal: false, vertical: true)
                    Text(subtitle)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .monospacedDigit()
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button { Task { await model.rerun() } } label: {
                    HStack(spacing: 6) {
                        if model.busy {
                            ProgressView().controlSize(.small)
                        } else {
                            Image(systemName: "arrow.clockwise")
                        }
                        Text(L10n.envRerun)
                    }
                }
                .buttonStyle(PrimaryButtonStyle())
                .disabled(model.busy)
            }
            .padding(20)
            if !never {
                Rectangle().fill(Palette.separator).frame(height: 1)
                HStack(spacing: 0) {
                    statTile(.pass, L10n.resultPass, s.pass)
                    tileDivider
                    statTile(.blocked, L10n.resultFail, s.fail)
                    tileDivider
                    statTile(.checking, L10n.resultUnknown, s.unknown)
                    tileDivider
                    statTile(.local, L10n.resultSkipped, s.skipped)
                }
                .padding(.vertical, 12)
            }
        }
        .heroBackground(tone)
    }

    private var tileDivider: some View {
        Rectangle().fill(Palette.separator).frame(width: 1, height: 34)
    }

    private func statTile(_ tone: StatusTone, _ label: String, _ n: Int) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text("\(n)")
                .font(.system(size: 22, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .foregroundStyle(n > 0 ? Palette.tone(tone) : Palette.gray)
            HStack(spacing: 5) {
                Circle().fill(Palette.tone(tone)).frame(width: 6, height: 6)
                Text(label).font(.caption).foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 20)
        .accessibilityElement(children: .combine)
    }

    // MARK: 检测项

    private func itemSection(_ title: String, icon: String, footer: String, list: [EnvRow]) -> some View {
        let passed = list.filter { $0.result == "pass" }.count
        return CardSection(title, icon: icon, footer: footer, trailing: {
            InfoPill(text: L10n.envSectionPassed(passed, list.count))
        }) {
            ForEach(Array(list.enumerated()), id: \.element.id) { i, r in
                if i > 0 && list[i - 1].result != "fail" && r.result != "fail" { RowSeparator(inset: 58) }
                row(r)
            }
        }
    }

    private func row(_ r: EnvRow) -> some View {
        let title = EnvModel.resultTitle(r.result)
        return HStack(alignment: .top, spacing: 12) {
            IconBadge(symbol: StatusMark.symbol(r.tone), tone: r.tone, size: 30)
                .accessibilityLabel(Text(title))
            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(r.name).font(.system(size: 13.5, weight: .semibold))
                    Text(r.id)
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundStyle(.tertiary)
                    Spacer(minLength: 8)
                    Text(title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Palette.tone(r.tone))
                }
                if !r.detail.isEmpty {
                    Text(r.detail)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineSpacing(1.5)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if !r.fix.isEmpty {
                    HStack(alignment: .top, spacing: 7) {
                        Image(systemName: "lightbulb.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Palette.accent)
                            .padding(.top, 1.5)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(L10n.envFixLabel)
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(Palette.accent)
                            Text(r.fix)
                                .font(.caption)
                                .foregroundStyle(.primary)
                                .lineSpacing(1.5)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 8)
                    .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Palette.box))
                    .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Palette.accentSoft).padding(-0.5))
                    .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Palette.accentLine, lineWidth: 1))
                    .padding(.top, 2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            control(r)
                .frame(width: 40, alignment: .trailing)
                .padding(.top, 4)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .fill(r.result == "fail" ? Palette.redSoft : Palette.clear)
                .padding(5)
        )
    }

    @ViewBuilder private func control(_ r: EnvRow) -> some View {
        if r.hard {
            Image(systemName: "lock.fill")
                .font(.system(size: 11))
                .foregroundStyle(.tertiary)
                .help(L10n.hardItemLocked)
                .accessibilityLabel(Text(L10n.hardItemLocked))
        } else {
            Toggle(r.name, isOn: Binding(get: { r.enabled }, set: { on in Task { await model.setEnabled(r.id, on) } }))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.small)
        }
    }

    // MARK: 历史

    private var historySection: some View {
        CardSection(L10n.envHistoryTitle, icon: "clock.arrow.circlepath", trailing: {
            if !model.history.isEmpty {
                Button(L10n.envHistoryClear) { Task { await model.clearHistory() } }
                    .buttonStyle(SecondaryButtonStyle(compact: true))
                    .disabled(model.busy)
            }
        }) {
            if let t = model.historyEmptyText {
                CardRow(verticalPadding: 14) {
                    IconBadge(symbol: "clock", size: 30)
                    Text(t).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
            }
            if !model.history.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(Array(model.history.enumerated()), id: \.element.id) { i, h in
                        historyEntry(h, last: i == model.history.count - 1)
                    }
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 16)
            }
        }
    }

    private func historyEntry(_ h: EnvHistoryRow, last: Bool) -> some View {
        let tone = StatusTone.checkResult(h.hard)
        let verdict = h.hard == "pass" ? L10n.envHistoryHardPass : (h.hard == "fail" ? L10n.envHistoryHardFail : L10n.envHistoryHardOther)
        return HStack(alignment: .top, spacing: 12) {
            VStack(spacing: 4) {
                Circle()
                    .fill(Palette.tone(tone))
                    .frame(width: 10, height: 10)
                    .overlay(Circle().strokeBorder(Palette.toneSoft(tone), lineWidth: 3).frame(width: 18, height: 18))
                    .frame(width: 18, height: 18)
                if !last {
                    Rectangle().fill(Palette.separator).frame(width: 2).frame(maxHeight: .infinity)
                }
            }
            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline) {
                    Text(verdict).font(.system(size: 13, weight: .semibold))
                    Spacer(minLength: 8)
                    Text(L10n.envTime(h.at))
                        .font(.caption)
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                }
                if let u = h.until {
                    Text(L10n.envHistoryUntil(L10n.envTime(u)))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .monospacedDigit()
                }
                if !h.changes.isEmpty {
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 6, alignment: .leading)], alignment: .leading, spacing: 6) {
                        ForEach(h.changes) { c in changeChip(c) }
                    }
                    .padding(.top, 2)
                }
            }
            .padding(.top, 1)
            .padding(.bottom, last ? 0 : 16)
        }
        .fixedSize(horizontal: false, vertical: true)
    }

    private func changeChip(_ c: EnvHistoryChange) -> some View {
        HStack(spacing: 5) {
            Text(c.id)
                .font(.system(size: 11, weight: .medium, design: .monospaced))
                .foregroundStyle(.secondary)
            Text(c.from.isEmpty ? "—" : EnvModel.resultTitle(c.from))
                .foregroundStyle(Palette.tone(StatusTone.checkResult(c.from)))
            Image(systemName: "arrow.right")
                .font(.system(size: 8, weight: .bold))
                .foregroundStyle(.tertiary)
            Text(EnvModel.resultTitle(c.to))
                .fontWeight(.semibold)
                .foregroundStyle(Palette.tone(StatusTone.checkResult(c.to)))
        }
        .font(.caption)
        .padding(.horizontal, 8)
        .padding(.vertical, 3.5)
        .background(Capsule().fill(Palette.graySoft))
        .overlay(Capsule().strokeBorder(Palette.boxLine, lineWidth: 0.5))
        .accessibilityElement(children: .combine)
    }

    // MARK: 设备体检

    private var deviceSection: some View {
        CardSection(L10n.envDevice, icon: "doc.text.magnifyingglass") {
            CardRow(alignment: .top, verticalPadding: 14) {
                IconBadge(symbol: "doc.text.magnifyingglass", size: 30)
                Text(model.deviceCheckText)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.top, 5)
                Button { Task { await model.runDevice() } } label: {
                    Label(L10n.deviceCheckRun, systemImage: "magnifyingglass")
                }
                .buttonStyle(SecondaryButtonStyle())
                .disabled(model.busy)
            }
        }
    }
}

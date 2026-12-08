// 联网记录（设计 v0.80）：开关、筛选；访问和 DNS 分开看，各自分组或按时间逐条。页面打开时每 3 秒刷新一次。文字都来自 L10n。
import AbroadAPI
import AbroadKit
import SwiftUI

struct NetLogPage: View {
    @ObservedObject var model: NetLogModel

    var body: some View {
        LoadStateView(state: model.state, retry: { Task { await model.load() } }) {
            PageScroll {
                hero
                filters
                switch (model.kind, model.mode) {
                case (_, .records): recordsSection
                case (.conn, .apps): appsSection
                case (.dns, .apps): dnsSection
                }
                if let note = model.view?.note, !note.isEmpty {
                    CardSection(L10n.nlNoteSection, icon: "info.circle") {
                        CardRow { Text(note).font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true) }
                    }
                }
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
        .onChange(of: model.mode) { _, _ in Task { await model.load() } }
        .onChange(of: model.kind) { _, _ in Task { await model.load() } }
        .onChange(of: model.problemsOnly) { _, _ in Task { await model.load() } }
        .onChange(of: model.claudeOnly) { _, _ in Task { await model.load() } }
        .onChange(of: model.appFilter) { _, _ in Task { await model.load() } }
        .onChange(of: model.domainFilter) { _, _ in Task { await model.load() } }
    }

    // MARK: 总览

    private var hero: some View {
        let st = model.status
        let on = st?.on ?? false
        let apps = model.summary?.apps ?? []
        var proxied: Int64 = 0, direct: Int64 = 0, blocked: Int64 = 0, failed: Int64 = 0
        for a in apps {
            failed += a.failed ?? 0
            for (k, v) in a.actions ?? [:] {
                if k.hasPrefix("proxy:") { proxied += v } else if k == "direct" { direct += v } else { blocked += v }
            }
        }
        return HeroCard(
            tone: on ? (model.enabled ? .pass : .attention) : .local,
            symbol: "list.bullet.rectangle",
            title: on ? L10n.nlHeroOn : L10n.nlHeroOff,
            subtitle: st.map { NetLogDisplay.statusLine($0, enabled: model.enabled) },
            stats: [
                HeroStat(label: L10n.nlStatRecords, value: "\(st?.count ?? 0)", tone: nil),
                HeroStat(label: L10n.nlStatProxied, value: "\(proxied)", tone: .pass),
                HeroStat(label: L10n.nlStatDirect, value: "\(direct)", tone: .attention),
                HeroStat(label: L10n.nlStatBlocked, value: "\(blocked)", tone: .blocked),
                HeroStat(label: L10n.nlStatFailed, value: "\(failed)", tone: .blocked),
            ]
        ) {
            VStack(alignment: .trailing, spacing: 8) {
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
                Button(L10n.nlClear) { Task { await model.clear() } }
                    .buttonStyle(SecondaryButtonStyle(compact: true))
                    .disabled((st?.count ?? 0) == 0)
            }
            .disabled(model.busy)
        }
    }

    // MARK: 筛选

    private var filters: some View {
        CardSection(nil) {
            CardRow {
                Picker(L10n.nlKindConn, selection: $model.kind) {
                    Text(L10n.nlKindConn).tag(NetLogModel.Kind.conn)
                    Text(L10n.nlKindDNS).tag(NetLogModel.Kind.dns)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .fixedSize()
                Picker(L10n.nlModeApps, selection: $model.mode) {
                    Text(L10n.nlModeApps).tag(NetLogModel.Mode.apps)
                    Text(L10n.nlModeRecords).tag(NetLogModel.Mode.records)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .fixedSize()
                Spacer(minLength: 0)
            }
            RowSeparator()
            CardRow {
                StyledTextField(placeholder: L10n.nlFilterApp, text: $model.appFilter)
                StyledTextField(placeholder: L10n.nlFilterDomain, text: $model.domainFilter)
            }
            RowSeparator()
            CardRow {
                Toggle(L10n.nlProblemsOnly, isOn: $model.problemsOnly)
                if model.kind == .conn { Toggle(L10n.nlClaudeOnly, isOn: $model.claudeOnly) }
                Spacer(minLength: 0)
            }
        }
    }

    // MARK: 逐条记录

    private var recordsSection: some View {
        let rs = model.records
        return CardSection(model.kind == .dns ? L10n.nlDNSRecordsSection : L10n.nlConnRecordsSection, icon: "list.bullet", footer: rs.isEmpty ? nil : L10n.nlShowing(rs.count, limit: NetLogModel.listLimit)) {
            if rs.isEmpty {
                CardRow { Text(L10n.nlEmpty).foregroundStyle(.secondary) }
            }
            ForEach(Array(rs.enumerated()), id: \.element.id) { i, r in
                if i > 0 { RowSeparator() }
                RecordRow(r: r)
            }
        }
    }

    // MARK: 按应用汇总

    private var appsSection: some View {
        let apps = model.apps
        return CardSection(L10n.nlAppsSection, icon: "square.grid.2x2") {
            if apps.isEmpty {
                CardRow { Text(L10n.nlEmpty).foregroundStyle(.secondary) }
            } else {
                CardRow(verticalPadding: 6) {
                    Spacer(minLength: 0)
                    Button(model.allAppsExpanded ? L10n.nlCollapseAll : L10n.nlExpandAll) { model.toggleAllApps() }
                        .buttonStyle(.link)
                        .font(.caption)
                }
                RowSeparator()
            }
            ForEach(Array(apps.enumerated()), id: \.element.app) { i, a in
                if i > 0 { RowSeparator() }
                AppStatRow(a: a, expanded: model.expandedApps.contains(a.app), targets: model.targets,
                           toggle: { model.toggleApp(a.app) },
                           toggleTarget: { d in Task { await model.toggleTarget(app: a.app, target: d) } })
            }
        }
    }

    // MARK: DNS 按域名

    private var dnsSection: some View {
        let ds = model.dnsDomains
        return CardSection(L10n.nlDNSSection, icon: "network") {
            if ds.isEmpty {
                CardRow { Text(L10n.nlEmpty).foregroundStyle(.secondary) }
            }
            ForEach(Array(ds.enumerated()), id: \.element.domain) { i, d in
                if i > 0 { RowSeparator() }
                let k = NetLogTargets.key(app: nil, target: d.domain)
                DNSStatRow(d: d, expanded: model.targets.isOpen(k), records: model.targets.list(k)) {
                    Task { await model.toggleDNS(d.domain) }
                }
            }
        }
    }
}

/// DNS 一个域名的汇总：次数、应答码、应答（假地址、真实地址、空）、查询类型；点开看逐条查询。
struct DNSStatRow: View {
    let d: NetlogDNSStat
    let expanded: Bool
    let records: [NetlogRecord]?
    let toggle: () -> Void
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: expanded ? "chevron.down" : "chevron.right")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 9)
                VStack(alignment: .leading, spacing: 1) {
                    Text(d.domain)
                        .font(.system(size: 12, design: .monospaced))
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .textSelection(.enabled)
                    Text(NetLogDisplay.dnsLine(d))
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                InfoPill(text: L10n.nlDomainCount(d.count), monospaced: true)
                HStack(spacing: 4) {
                    ForEach((d.rcodes ?? [:]).keys.sorted(), id: \.self) { rc in
                        StatusBadge(tone: rc == "NOERROR" ? .local : .blocked, text: L10n.nlCountBadge(rc, d.rcodes?[rc] ?? 0))
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 6)
            .contentShape(Rectangle())
            .onTapGesture(perform: toggle)
            if expanded {
                VStack(alignment: .leading, spacing: 0) {
                    if let rs = records {
                        if rs.isEmpty { note(L10n.nlTargetEmpty) }
                        ForEach(rs, id: \.id) { r in
                            HStack(spacing: 8) {
                                Text(NetLogDisplay.clock(r.time))
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundStyle(.secondary)
                                    .frame(width: 58, alignment: .leading)
                                Text(NetLogDisplay.detail(r))
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                Text(NetLogDisplay.appName(r.app))
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                            }
                            .padding(.vertical, 2)
                        }
                        if rs.count >= NetLogTargets.limit { note(L10n.nlTargetLimited(NetLogTargets.limit)) }
                    } else {
                        note(L10n.nlTargetLoading)
                    }
                }
                .padding(.leading, 41)
                .padding(.trailing, 16)
                .padding(.bottom, 4)
            }
        }
    }

    private func note(_ t: String) -> some View {
        Text(t).font(.caption).foregroundStyle(.secondary).padding(.vertical, 3)
    }
}

/// 一条记录：时间、域名、去向徽标、应用；下面一行是协议、目的、判定理由。
struct RecordRow: View {
    let r: NetlogRecord
    var body: some View {
        CardRow(alignment: .top, verticalPadding: 7) {
            Text(NetLogDisplay.clock(r.time))
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(.secondary)
                .frame(width: 58, alignment: .leading)
                .padding(.top, 2)
            VStack(alignment: .leading, spacing: 2) {
                Text(NetLogDisplay.target(r))
                    .font(.system(size: 12.5, weight: .medium, design: .monospaced))
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .textSelection(.enabled)
                Text(NetLogDisplay.detail(r))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            VStack(alignment: .trailing, spacing: 3) {
                if r.kind == "dns" {
                    StatusBadge(tone: NetLogDisplay.tone(r), text: r.rcode ?? L10n.nlDNS)
                } else {
                    StatusBadge(tone: NetLogDisplay.tone(r), text: NetLogDisplay.actionText(r.action))
                }
                HStack(spacing: 4) {
                    if r.claude == true { InfoPill(text: L10n.nlClaudeTag) }
                    Text(NetLogDisplay.appName(r.app))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
        }
    }
}

/// 按应用汇总的一组：应用名和各去向的条数；点这一行展开或收起它访问过的域名。
struct AppStatRow: View {
    let a: NetlogAppStat
    let expanded: Bool
    let targets: NetLogTargets
    let toggle: () -> Void
    let toggleTarget: (String) -> Void
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            CardRow {
                Image(systemName: expanded ? "chevron.down" : "chevron.right")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 10)
                IconBadge(symbol: a.claude == true ? "sparkles" : "app", tone: (a.actions?["direct"] ?? 0) > 0 ? .attention : .pass, size: 28)
                RowLabel(title: NetLogDisplay.appName(a.app), detail: L10n.nlAppLine(a.conns, failed: a.failed ?? 0), bold: true)
                ActionBadges(actions: a.actions ?? [:])
            }
            .contentShape(Rectangle())
            .onTapGesture(perform: toggle)
            if expanded {
                ForEach(a.domains ?? [], id: \.domain) { d in
                    let k = NetLogTargets.key(app: a.app, target: d.domain)
                    DomainStatRow(d: d, indent: 74, expanded: targets.isOpen(k), records: targets.list(k)) { toggleTarget(d.domain) }
                }
            }
        }
    }
}

/// 一个域名的汇总行（两个页面共用）；给了 toggle 时点它展开或收起这一行的逐条连接。
struct DomainStatRow: View {
    let d: NetlogDomainStat
    var indent: CGFloat = 56
    var expanded = false
    var records: [NetlogRecord]?
    var toggle: (() -> Void)?
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            summary
                .contentShape(Rectangle())
                .onTapGesture { toggle?() }
            if expanded {
                VStack(alignment: .leading, spacing: 0) {
                    if let rs = records {
                        if rs.isEmpty {
                            note(L10n.nlTargetEmpty)
                        }
                        ForEach(rs, id: \.id) { TargetRecordRow(r: $0) }
                        if rs.count >= NetLogTargets.limit { note(L10n.nlTargetLimited(NetLogTargets.limit)) }
                    } else {
                        note(L10n.nlTargetLoading)
                    }
                }
                .padding(.leading, indent + 16)
                .padding(.trailing, 16)
                .padding(.bottom, 4)
            }
        }
    }

    private func note(_ t: String) -> some View {
        Text(t).font(.caption).foregroundStyle(.secondary).padding(.vertical, 3)
    }

    private var summary: some View {
        HStack(spacing: 10) {
            if toggle != nil {
                Image(systemName: expanded ? "chevron.down" : "chevron.right")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 9)
            }
            VStack(alignment: .leading, spacing: 1) {
                Text(d.domain)
                    .font(.system(size: 12, design: .monospaced))
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .textSelection(.enabled)
                if let rs = d.reasons, !rs.isEmpty {
                    Text(rs.map { L10n.nlReason($0) }.joined(separator: L10n.listSeparator))
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            InfoPill(text: L10n.nlDomainCount(d.count), monospaced: true)
            ActionBadges(actions: d.actions ?? [:], failed: d.failed ?? 0)
        }
        .padding(.leading, indent)
        .padding(.trailing, 16)
        .padding(.vertical, 4)
    }
}

/// 展开后的一条连接：时间、协议·目的·理由·错误、去向。
struct TargetRecordRow: View {
    let r: NetlogRecord
    var body: some View {
        HStack(spacing: 8) {
            Text(NetLogDisplay.clock(r.time))
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(.secondary)
                .frame(width: 58, alignment: .leading)
            Text(NetLogDisplay.detail(r))
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.middle)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
            StatusBadge(tone: NetLogDisplay.tone(r), text: NetLogDisplay.actionText(r.action))
        }
        .padding(.vertical, 2)
    }
}

/// 各去向的条数徽标（走代理青色、直连黄色、拦截红色）。
struct ActionBadges: View {
    let actions: [String: Int64]
    var failed: Int64 = 0
    var body: some View {
        HStack(spacing: 4) {
            ForEach(actions.keys.sorted(), id: \.self) { k in
                StatusBadge(tone: NetLogDisplay.actionTone(k), text: L10n.nlCountBadge(NetLogDisplay.actionText(k), actions[k] ?? 0))
            }
            if failed > 0 {
                StatusBadge(tone: .blocked, text: L10n.nlCountBadge(L10n.nlFailed, failed))
            }
        }
    }
}

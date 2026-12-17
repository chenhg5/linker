import SwiftUI

/// Home, after the desktop's Home page (web/src/pages/Home.tsx): a compact
/// status card (state, a small Turn on / Disconnect button, live traffic),
/// the line in use, the mode, and the fastest lines, on one screen. The
/// button turns the VPN on and off, as before.
struct HomeView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage(OnboardingView.key) private var guide = ""
    /// The tap that turned Linker on or off is in progress (the control
    /// shows a spinner only for its own action).
    @State private var toggling = false
    /// A mode just picked, shown until the status says it.
    @State private var pendingMode: String?

    var body: some View {
        NavigationStack {
            if model.status != nil, OnboardingView.shows(state: guide, nodes: model.status?.nodes) {
                OnboardingView()
            } else {
                home
            }
        }
    }

    // MARK: State, as the desktop works it out

    private var group: GroupState? { model.mainGroup }

    /// The line traffic leaves from now, following nested groups.
    private var node: String? {
        guard let g = group else { return nil }
        let n = (g.now?.isEmpty == false ? g.now : nil) ?? g.selected
        return n.isEmpty ? nil : n
    }

    private var isAuto: Bool {
        guard let g = group else { return false }
        return model.status?.groups?.contains { $0.name == g.selected && $0.type == "url-test" } == true
    }

    /// DIRECT is no line at all: Home says so instead of naming a place.
    private var direct: Bool { node == "DIRECT" }

    private var place: Place? {
        guard let n = node, !direct else { return nil }
        let r = model.regions[n]
        return placeOf(n, country: r?.country, city: r?.city)
    }

    private var paused: Bool { model.running && model.status?.mode == "direct" }
    private var active: Bool { model.running && !paused }

    // MARK: Page

    private var home: some View {
        ScrollView {
            VStack(spacing: Space.m) {
                hero
                lineCard
                modeCard
                sitesCard
                fastestCard
            }
            .padding(.horizontal, Space.l)
            .padding(.top, Space.xs)
            .padding(.bottom, tabBarClearance + Space.l)
        }
        .background(Palette.bg)
        .navigationTitle("Linker")
        // A small title: Home fits one screen without scrolling.
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            model.loadRegions()
            model.loadDelays()
        }
        // The exit IP is measured once the line carries traffic.
        .onChange(of: model.running) { _, on in
            if on { model.loadRegions() }
        }
        .onChange(of: model.busy) { _, busy in
            if !busy { toggling = false }
        }
        .onChange(of: model.status?.mode) { _, _ in pendingMode = nil }
        .onChange(of: model.errorMessage) { _, e in
            if e != nil { pendingMode = nil }
        }
        .sensoryFeedback(trigger: model.running) { _, on in
            on ? SensoryFeedback.success : SensoryFeedback.impact(weight: .light)
        }
    }

    // MARK: Connection

    /// The desktop's status card: the state and a small Turn on /
    /// Disconnect button on one row, what the connection is doing under
    /// it, and live traffic. No oversized control: it wasted space and was
    /// easy to hit by accident.
    private var hero: some View {
        VStack(alignment: .leading, spacing: Space.m) {
            HStack(spacing: Space.s + 2) {
                StatusDot(state: active ? .on : paused ? .paused : .off)
                Text(Words.ui(paused ? "home.paused" : model.running ? "home.connected" : "home.notConnected"))
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(Palette.fg)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: Space.s)
                toggleButton
            }

            statusLines

            Rectangle().fill(Palette.line).frame(height: 0.5)

            HStack(spacing: Space.l) {
                trafficItem(icon: "arrow.up", label: Words.ui("ov.upload"), bps: model.traffic?.upBps, total: model.traffic?.upTotal)
                trafficItem(icon: "arrow.down", label: Words.ui("ov.download"), bps: model.traffic?.downBps, total: model.traffic?.downTotal)
            }
        }
        .card(padding: Space.l)
    }

    /// Turn on (the accent, as the desktop's btn-primary) or Disconnect (a
    /// quiet button); a spinner while its own action runs.
    private var toggleButton: some View {
        let on = model.running
        return Button {
            guard !model.busy else { return }
            toggling = true
            model.toggle()
        } label: {
            HStack(spacing: 5) {
                if toggling && model.busy {
                    ProgressView().controlSize(.small)
                } else {
                    Image(systemName: "power").imageScale(.small)
                }
                Text(Words.ui(on ? "home.disconnect" : "home.turnOn"))
            }
        }
        .buttonStyle(SmallButtonStyle(prominent: !on))
        .disabled(model.status == nil)
    }

    /// What the connection is doing, in the desktop's words; why the last
    /// start failed when Linker is off.
    @ViewBuilder
    private var statusLines: some View {
        VStack(alignment: .leading, spacing: 2) {
            if paused {
                Text(Words.ui("home.pausedBodyMode"))
                    .font(.lkBody)
                    .foregroundStyle(Palette.muted)
            } else if model.running {
                Text(usingText)
                    .font(.lkBody)
                    .foregroundStyle(Palette.muted)
                if let q = qualityText {
                    Text(q.text)
                        .font(.lkBodyEmphasis)
                        .foregroundStyle(q.tone)
                }
                if direct || Quality(node.flatMap { model.delays[$0] }) == .down {
                    Button(Words.ui(direct ? "home.pickLine" : "home.switchLine")) { model.tab = .lines }
                        .font(.lkBodyEmphasis)
                }
            } else if let error = model.status?.lastError, !error.isEmpty {
                let known = Words.reason(model.status?.lastErrorCode, model.status?.lastErrorArgs)
                Text(known?.text ?? error)
                    .font(.lkBody)
                    .foregroundStyle(Palette.bad)
                if let hint = known?.hint, !hint.isEmpty {
                    Text(hint).font(.lkCaption).foregroundStyle(Palette.muted)
                }
            } else {
                Text(Words.ui("home.tapToConnect"))
                    .font(.lkBody)
                    .foregroundStyle(Palette.muted)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .multilineTextAlignment(.leading)
        .fixedSize(horizontal: false, vertical: true)
    }

    private var usingText: String {
        if direct { return Words.ui("home.usingDirect") }
        guard let place else { return Words.ui("home.usingUnknown") }
        let name = isAuto ? Words.ui("home.autoPlace", ["place": place.place]) : place.place
        return Words.ui("home.using", ["place": name])
    }

    /// "Connection is great · 82 ms", once the line has been tested.
    private var qualityText: (text: String, tone: Color)? {
        guard let node, !direct else { return nil }
        let d = model.delays[node]
        switch Quality(d) {
        case .great: return (Words.ui("q.great") + ms(d), Palette.good)
        case .ok: return (Words.ui("q.ok") + ms(d), Palette.warn)
        case .slow: return (Words.ui("q.slow") + ms(d), Palette.bad)
        case .down: return (Words.ui("q.down"), Palette.bad)
        case .unknown: return nil
        }
    }

    private func ms(_ d: Delay?) -> String {
        d?.ms.map { " · \($0) ms" } ?? ""
    }

    /// "↑ 1.2 MB/s  340 MB": the speed now and the total since Linker
    /// started.
    private func trafficItem(icon: String, label: String, bps: Int64?, total: Int64?) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 5) {
            Image(systemName: icon)
                .font(.caption.weight(.semibold))
                .foregroundStyle(Palette.muted)
            Text(model.running && bps != nil ? formatSpeed(bps ?? 0) : "—")
                .font(.lkNumber(.subheadline, weight: .semibold))
                .foregroundStyle(Palette.fg)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .contentTransition(.numericText())
            if let total {
                Text(formatBytes(total))
                    .font(.lkNumber(.caption2))
                    .foregroundStyle(Palette.muted)
                    .lineLimit(1)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(label))
        .accessibilityValue(Text(verbatim: model.running && bps != nil ? formatSpeed(bps ?? 0) : "—"))
    }

    // MARK: Line

    private var lineCard: some View {
        Button {
            model.tab = group == nil ? .settings : .lines
        } label: {
            VStack(alignment: .leading, spacing: Space.s) {
                CardHeader(title: Words.ui("home.location"), action: Words.ui("home.change"))
                HStack(spacing: Space.m) {
                    FlagView(code: direct || group == nil ? nil : place?.code, size: .title)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(lineTitle)
                            .font(.lkHeadline)
                            .foregroundStyle(Palette.fg)
                            .lineLimit(1)
                        Text(lineSubtitle)
                            .font(.lkCaption)
                            .foregroundStyle(Palette.muted)
                            .lineLimit(1)
                    }
                    Spacer(minLength: Space.s)
                    if let node, !direct {
                        LatencyView(delay: model.delays[node], bars: true)
                    }
                }
            }
            .card(padding: Space.m + 2)
        }
        .buttonStyle(PressableStyle())
        .accessibilityElement(children: .combine)
        .accessibilityHint(Words.ui("home.change"))
    }

    private var lineTitle: String {
        guard group != nil else { return Words.ui("home.noLine") }
        if direct { return Words.ui("home.noLine") }
        if isAuto { return Words.ui("home.auto") }
        return place?.place ?? node ?? "—"
    }

    private var lineSubtitle: String {
        guard group != nil else { return String(localized: "Add a subscription or nodes in Settings.") }
        if direct { return Words.ui("home.noLineHint") }
        guard let node else { return "" }
        return model.status?.nicknames?[node] ?? place?.label ?? node
    }

    // MARK: Mode

    private var modeCard: some View {
        let mode = pendingMode ?? model.status?.mode ?? "rule"
        let options = [
            SegmentOption(value: "rule", label: Words.ui("home.mode.smart")),
            SegmentOption(value: "global", label: Words.ui("home.mode.allShort")),
            SegmentOption(value: "direct", label: Words.ui("home.mode.pause")),
        ]
        let explain = ["rule": "home.mode.smartBody", "global": "home.mode.allBody", "direct": "home.mode.pauseBody"][mode] ?? "home.mode.smartBody"
        return VStack(alignment: .leading, spacing: Space.s) {
            CardHeader(title: Words.ui("home.how"))
            LinkerSegmented(options: options, selection: mode) { m in
                pendingMode = m
                model.setMode(m)
            }
            Text(Words.ui(explain))
                .font(.lkCaption)
                .foregroundStyle(Palette.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
        .card(padding: Space.m + 2)
        .disabled(model.status == nil)
    }

    // MARK: Sites & services

    /// Routing by site and service: on iPhone it takes the place of the
    /// desktop's per-app choices (a Packet Tunnel cannot tell apps apart).
    private var sitesCard: some View {
        NavigationLink {
            SitesView()
        } label: {
            HStack(spacing: Space.m) {
                Image(systemName: "signpost.right.and.left")
                    .font(.body.weight(.medium))
                    .foregroundStyle(Palette.fg.opacity(0.7))
                    .frame(width: 32, height: 32)
                    .background(Palette.fg.opacity(0.06), in: RoundedRectangle(cornerRadius: Radius.control - 2, style: .continuous))
                VStack(alignment: .leading, spacing: 1) {
                    Text(Words.ui("sites.title"))
                        .font(.lkBodyEmphasis)
                        .foregroundStyle(Palette.fg)
                    Text(Words.ui("sites.subtitle"))
                        .font(.lkCaption)
                        .foregroundStyle(Palette.muted)
                        .lineLimit(1)
                }
                Spacer(minLength: Space.s)
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Palette.soft)
            }
            .card(padding: Space.m)
        }
        .buttonStyle(PressableStyle())
        .disabled(model.status == nil)
    }

    // MARK: Fastest lines

    /// The quickest tested lines of the main group. Display only, as on the
    /// desktop: lines are chosen on the Lines page.
    @ViewBuilder
    private var fastestCard: some View {
        let groups = Set((model.status?.groups ?? []).map(\.name))
        let lines = (group?.members ?? [])
            .filter { !groups.contains($0) && $0 != "DIRECT" && $0 != "REJECT" }
            .filter { model.delays[$0]?.ms != nil && (model.delays[$0]?.error ?? "").isEmpty }
            .sorted { (model.delays[$0]?.ms ?? 0) < (model.delays[$1]?.ms ?? 0) }
            .prefix(3)
        if !lines.isEmpty {
            Button {
                model.tab = .lines
            } label: {
                VStack(alignment: .leading, spacing: Space.xs) {
                    CardHeader(title: Words.ui("home.fastest"), action: Words.ui("home.all"))
                    VStack(spacing: 0) {
                        ForEach(Array(lines), id: \.self) { m in
                            fastestRow(m)
                        }
                    }
                }
                .card(padding: Space.m + 2)
            }
            .buttonStyle(PressableStyle())
        }
    }

    private func fastestRow(_ m: String) -> some View {
        let r = model.regions[m]
        let p = placeOf(m, country: r?.country, city: r?.city)
        let current = node == m
        return HStack(spacing: Space.m) {
            FlagView(code: p.code, size: .body)
            Text(model.status?.nicknames?[m] ?? p.label)
                .font(.lkBody)
                .foregroundStyle(Palette.fg)
                .lineLimit(1)
            if current { Badge(text: Words.ui("loc.current"), tone: .accent, filled: true) }
            Spacer(minLength: Space.s)
            Text(p.place)
                .font(.lkCaption)
                .foregroundStyle(Palette.muted)
                .lineLimit(1)
            Text("\(model.delays[m]?.ms ?? 0) ms")
                .font(.lkNumber(.caption))
                .foregroundStyle(Palette.fg)
                .frame(minWidth: 52, alignment: .trailing)
        }
        .frame(minHeight: 34)
        .accessibilityElement(children: .combine)
    }
}

import SwiftUI

struct DashboardView: View {
    let wallet: Wallet
    let dashboard: Dashboard
    @State private var discarding = false

    private var report: Report { dashboard.report }
    private var accounts: [Account] { report.accounts ?? [] }
    private var worthSign: Sign { Sign(report.worth) }
    private var canAdd: Bool {
        dashboard.space?.canWrite == true && wallet.pending == nil && !accounts.isEmpty
    }
    // Picking a date reloads immediately, like the web date field.
    private var reportDate: Binding<Date> {
        Binding(get: { dashboard.date ?? Date() }, set: { date in
            Task { await wallet.select(spaceID: dashboard.space?.id, date: date) }
        })
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    context
                    if let notice = wallet.notice { Callout(text: notice, symbol: "info.circle", color: Theme.violet) }
                    if report.incomplete == true {
                        Callout(text: "Incomplete subtotal · missing valuations", symbol: "exclamationmark.triangle.fill",
                                color: Theme.down)
                    }
                    ForEach(Array((report.warnings ?? []).enumerated()), id: \.offset) { _, warning in
                        Callout(text: warning)
                    }
                    if let pending = wallet.pending { retry(pending) }
                    worth
                    savings
                    accountsPanel(dashboard.space)
                    if let news = report.news { newsPanel(news) }
                    if dashboard.space != nil {
                        budgets
                        goals
                        history
                    } else {
                        Text("Choose a space from the title menu for budgets, goals and transactions.")
                            .font(.subheadline).foregroundStyle(.secondary).padding(.horizontal, 6)
                    }
                    device
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 24)
            }
            .background(Backdrop(sign: worthSign))
            .navigationTitle(dashboard.space?.name ?? "My share")
            .toolbarTitleMenu {
                Button("My share · all spaces", systemImage: "person.crop.circle") {
                    Task { await wallet.select(spaceID: nil) }
                }
                ForEach(dashboard.spaces) { space in
                    Button("\(space.name) · \(space.role)") { Task { await wallet.select(spaceID: space.id) } }
                }
            }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Refresh", systemImage: "arrow.clockwise") { Task { await wallet.refresh() } }
                }
                if canAdd, let space = dashboard.space {
                    ToolbarItem(placement: .primaryAction) {
                        NavigationLink {
                            EntryView(wallet: wallet, space: space, accounts: accounts)
                        } label: {
                            Label("New transaction", systemImage: "plus")
                        }
                        .buttonStyle(.glassProminent)
                    }
                }
            }
        }
        .tint(Theme.accent(worthSign))
    }

    private var context: some View {
        HStack(spacing: 10) {
            Text(dashboard.space.map { "Full space totals · \($0.role)" } ?? "Your share across spaces")
                .font(.subheadline).foregroundStyle(.secondary)
            Spacer()
            DatePicker("Report date", selection: reportDate, displayedComponents: .date)
                .labelsHidden()
            if dashboard.date != nil {
                Button("Today") { Task { await wallet.select(spaceID: dashboard.space?.id) } }
                    .buttonStyle(.glass)
                    .accessibilityLabel("Return to current report")
            }
        }
        .padding(.horizontal, 6)
    }

    private var worth: some View {
        VStack(alignment: .leading, spacing: 10) {
            PanelHeader(title: dashboard.space == nil ? "My net worth" : "Net worth",
                        detail: "\(report.incomplete == true ? "Subtotal · " : "")Last 6 months · EUR")
            Text(money(report.worth))
                .display(52, weight: 900, tracking: -0.065, style: .largeTitle)
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.5)
                .foregroundStyle(worthSign == .down ? Theme.down : Theme.ink)
            if let trend = report.trend, trend.count > 1 {
                WorthChart(points: trend, sign: worthSign)
                if trend.contains(where: { $0.stale == true }) {
                    Text("Amber points use stale valuations").font(.caption).foregroundStyle(.secondary)
                }
            }
        }
        .panel()
    }

    private var savings: some View {
        let sign = Sign(report.savings)
        return VStack(alignment: .leading, spacing: 10) {
            PanelHeader(title: "Monthly savings", detail: "To \(report.date)")
            Text(money(report.savings))
                .display(40, weight: 900, tracking: -0.065, style: .title1)
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.5)
            if let income = report.income, let expenses = report.expenses {
                Divider()
                LabeledContent {
                    Text(money(income)).monospacedDigit()
                } label: {
                    Label("Income", systemImage: "arrow.down.left")
                }
                LabeledContent {
                    Text(money(expenses)).monospacedDigit()
                } label: {
                    Label("Expenses", systemImage: "arrow.up.right")
                }
            }
        }
        .panel(tint: Theme.accent(sign).opacity(0.35))
    }

    private func accountsPanel(_ space: Space?) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            PanelHeader(title: "Accounts", detail: space == nil ? "Your share" : nil)
            if accounts.isEmpty {
                Text("No accounts in this report. Manage accounts in the web app.")
                    .font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(accounts) { account in
                ValueRow(symbol: symbol(account.kind), title: account.name,
                         meta: meta(account), value: account.display,
                         delta: account.gain.map { signedMoney($0) }, sign: account.sign)
                    .accessibilityHint(account.gain == nil ? "" : "Second amount is value minus money put in")
            }
            if let space, !space.canWrite {
                Text("Read-only access").font(.footnote).foregroundStyle(.secondary)
            }
        }
        .panel()
    }

    private func newsPanel(_ news: PortfolioNews) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            PanelHeader(title: "Portfolio news")
            if !news.status.isEmpty {
                Text(news.status).font(.subheadline).foregroundStyle(.secondary)
            } else if news.items.isEmpty {
                Text("No matching English headlines in the last seven days. Manage keywords in web Settings.")
                    .font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(news.items) { item in
                if let url = item.destination {
                    Link(destination: url) {
                        VStack(alignment: .leading, spacing: 4) {
                            Text("\(item.source) · \(item.published.prefix(10))")
                                .font(.caption).foregroundStyle(.secondary)
                            Label(item.title, systemImage: "arrow.up.right")
                                .labelStyle(TrailingIcon())
                                .font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                            Text(item.symbols.joined(separator: " · ")).font(.caption.weight(.semibold))
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            }
        }
        .panel()
    }

    private var budgets: some View {
        VStack(alignment: .leading, spacing: 14) {
            PanelHeader(title: "Budgets", detail: "This month · EUR")
            let items = report.budgets ?? []
            if items.isEmpty { Text("No budgets for this month.").font(.subheadline).foregroundStyle(.secondary) }
            ForEach(Array(items.enumerated()), id: \.offset) { _, budget in
                Meter(name: budget.category, trailing: "\(money(budget.left)) left",
                      caption: "\(money(budget.spent)) of \(money(budget.limit))",
                      amount: budget.spent, target: budget.limit, sign: Sign(budget.left))
            }
        }
        .panel()
    }

    private var goals: some View {
        VStack(alignment: .leading, spacing: 14) {
            PanelHeader(title: "Goals", detail: "EUR")
            let items = report.goals ?? []
            if items.isEmpty { Text("No goals yet.").font(.subheadline).foregroundStyle(.secondary) }
            ForEach(Array(items.enumerated()), id: \.offset) { _, goal in
                Meter(name: goal.name, trailing: money(goal.saved), caption: "Target \(money(goal.target))",
                      amount: goal.saved, target: goal.target, sign: .up)
            }
        }
        .panel()
    }

    private var history: some View {
        VStack(alignment: .leading, spacing: 8) {
            PanelHeader(title: "Transactions", detail: "All dates")
            if dashboard.history.isEmpty {
                Text("No transactions on this page.").font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(dashboard.history) { transaction in
                let account = dashboard.account(transaction.account)
                let amount = money(transaction.amount, currency: transaction.currency ?? account?.currency ?? "EUR")
                let title = [transaction.note, transaction.category].first { !$0.isEmpty } ?? transaction.kind.capitalized
                ValueRow(symbol: transaction.isOutgoing ? "arrow.up.right" : "arrow.down.left",
                         title: title,
                         meta: "\(transaction.date) · \(account?.name ?? transaction.account) · \(transaction.kind)",
                         value: (transaction.isOutgoing ? "−" : "+") + amount)
            }
            HStack {
                if dashboard.offset > 0 { pageButton("Newer", delta: -50) }
                Spacer()
                if dashboard.history.count == 50 { pageButton("Older", delta: 50) }
            }
        }
        .panel()
    }

    private func retry(_ attempt: Attempt) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            PanelHeader(title: "Save not confirmed")
            Text("\(attempt.space.name) · \(attempt.entry.date) · \(attempt.entry.kind.rawValue)")
            Text("\(attempt.entry.amount) · \(attempt.entry.category)").monospacedDigit()
            Text("Check history before retrying. Retry uses the same transaction ID.")
                .font(.footnote).foregroundStyle(.secondary)
            if let space = dashboard.space, space.id == attempt.space.id, space.canWrite,
               let account = dashboard.account(attempt.entry.account) {
                Button("Retry in \(account.name) (\(account.currency))") { Task { await wallet.retry() } }
                    .buttonStyle(.glassProminent)
            } else {
                Text("Retry requires write access to the original space and account.").font(.footnote)
            }
            Button("Discard retry details", role: .destructive) { discarding = true }
                .confirmationDialog("Discard retry details?", isPresented: $discarding) {
                    Button("Discard", role: .destructive) { wallet.discardAttempt() }
                } message: {
                    Text("This won’t undo a transaction already accepted by the server.")
                }
        }
        .panel(tint: Theme.stale.opacity(0.25))
    }

    private var device: some View {
        VStack(alignment: .leading, spacing: 10) {
            PanelHeader(title: "Paired device")
            Identity(wallet: wallet)
            if wallet.lockAvailable {
                Toggle("Require \(wallet.biometry.name)", isOn: Binding(
                    get: { wallet.lockEnabled },
                    set: { on in Task { await wallet.setLock(on) } }
                ))
                Text("Asked when opening the app and after it was in the background. The passcode works as a fallback. Turning off the iPhone passcode removes the pairing.")
                    .font(.footnote).foregroundStyle(.secondary)
            }
            ForgetButton(wallet: wallet)
        }
        .panel()
    }

    private func pageButton(_ title: String, delta: Int) -> some View {
        Button(title) {
            Task {
                await wallet.select(spaceID: dashboard.space?.id, date: dashboard.date,
                                    offset: dashboard.offset + delta)
            }
        }
        .buttonStyle(.glass)
    }

    private func symbol(_ kind: String?) -> String {
        switch kind {
        case "brokerage": return "chart.line.uptrend.xyaxis"
        case "asset": return "house"
        case "debt": return "creditcard"
        default: return "banknote"
        }
    }

    private func meta(_ account: Account) -> String {
        var parts = [account.kind ?? "account", money(account.balance, currency: account.currency)]
        if let share = account.share, share != "100" { parts.append("\(share)% share") }
        return parts.joined(separator: " · ")
    }
}

private struct TrailingIcon: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 4) {
            configuration.title
            configuration.icon.imageScale(.small)
        }
    }
}

private struct Meter: View {
    let name: String
    let trailing: String
    let caption: String
    let amount: String
    let target: String
    let sign: Sign

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(name).font(.body.weight(.semibold))
                Spacer()
                Text(trailing).monospacedDigit().foregroundStyle(sign == .down ? Theme.down : Theme.ink)
            }
            if let value = decimal(amount), let limit = decimal(target), limit > 0 {
                let ratio = NSDecimalNumber(decimal: value / limit).doubleValue
                ProgressView(value: min(max(ratio, 0), 1))
                    .tint(LinearGradient(colors: [Theme.accent(sign), Theme.violet], startPoint: .leading, endPoint: .trailing))
                    .accessibilityHidden(true)
            }
            Text(caption).font(.footnote).foregroundStyle(.secondary).monospacedDigit()
        }
        .accessibilityElement(children: .combine)
    }
}

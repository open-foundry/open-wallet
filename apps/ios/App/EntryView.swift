import SwiftUI

struct EntryView: View {
    let wallet: Wallet
    let space: Space
    let accounts: [Account]
    @State private var accountID = ""
    @State private var date = Date()
    @State private var kind = EntryKind.expense
    @State private var amount = ""
    @State private var category = ""
    @State private var note = ""
    @State private var invalid = false

    var body: some View {
        Form {
            Section(space.name) {
                Picker("Account", selection: $accountID) {
                    Text("Choose an account").tag("")
                    ForEach(accounts) { account in
                        Text("\(account.name) · \(account.currency)").tag(account.id)
                    }
                }
                Picker("Type", selection: $kind) {
                    ForEach(EntryKind.allCases, id: \.self) { kind in
                        Text(kind.rawValue.capitalized).tag(kind)
                    }
                }.pickerStyle(.segmented)
                DatePicker("Booking date", selection: $date, displayedComponents: .date)
                TextField("Amount in account currency", text: $amount)
                    .keyboardType(.decimalPad)
                TextField("Category", text: $category)
                TextField("Note (optional)", text: $note, axis: .vertical)
            }
            Section {
                if invalid {
                    Text("Select an account, enter a positive amount without grouping separators and a category. Limit category to 100 bytes and note to 500 bytes.")
                        .foregroundStyle(Theme.down)
                }
                Button("Save transaction", systemImage: "arrow.up.circle") {
                    guard let entry = Entry(date: date, account: accountID, kind: kind,
                                            amount: amount, category: category, note: note) else {
                        invalid = true
                        return
                    }
                    Task { await wallet.submit(entry, in: space.id) }
                }
                .buttonStyle(.glassProminent)
                .frame(maxWidth: .infinity)
            } footer: {
                Text("Use a dot or comma for decimals. Entries are sent immediately, never queued offline.")
            }
            .listRowBackground(Color.clear)
        }
        .scrollContentBackground(.hidden)
        .background(Backdrop())
        .navigationTitle("New transaction")
        .navigationBarTitleDisplayMode(.inline)
        .scrollDismissesKeyboard(.interactively)
        .onAppear { wallet.beginEditing() }
        .onDisappear { Task { await wallet.endEditing() } }
    }
}

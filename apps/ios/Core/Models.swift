import Foundation

struct Pairing: Codable {
    let token: String
    let username: String
}

struct Device: Codable {
    let server: String
    let pairing: Pairing
}

protocol DeviceStore {
    func read() throws -> Device?
    /// Protected items need Face ID, Touch ID or the passcode to be read.
    func save(_ device: Device, protected: Bool) throws
    func remove() throws
    /// Whether a pairing is stored, without prompting for authentication.
    func exists() throws -> Bool
}

enum Biometry: Equatable {
    case none, passcode, faceID, touchID, opticID

    var name: String {
        switch self {
        case .none, .passcode: return "Passcode"
        case .faceID: return "Face ID"
        case .touchID: return "Touch ID"
        case .opticID: return "Optic ID"
        }
    }
}

protocol Biometrics {
    var kind: Biometry { get }
    func authenticate(reason: String) async -> Bool
}

struct NoBiometrics: Biometrics {
    var kind: Biometry { .none }
    func authenticate(reason: String) async -> Bool { true }
}

struct Profile: Decodable {
    let username: String
    let spaces: [Space]?
}

struct Space: Decodable, Identifiable {
    let id: String
    let name: String
    let role: String

    var canWrite: Bool {
        id != "personal" && (role == "owner" || role == "editor")
    }
}

struct Report: Decodable {
    let date: String
    let worth: String
    let savings: String
    let income: String?
    let expenses: String?
    let trend: [Point]?
    let incomplete: Bool?
    let warnings: [String]?
    let accounts: [Account]?
    let budgets: [Budget]?
    let goals: [Goal]?
    let news: PortfolioNews?
}

struct PortfolioNews: Decodable {
    let status: String
    let items: [Headline]
}

struct Headline: Decodable, Identifiable {
    let title: String
    let source: String
    let published: String
    let symbols: [String]
    let link: String
    var id: String { link }

    var destination: URL? {
        guard let url = URL(string: link), url.scheme == "https", url.host != nil,
              url.user == nil, url.password == nil else { return nil }
        return url
    }
}

struct Point: Decodable, Identifiable {
    let date: String
    let worth: String
    let incomplete: Bool?
    let stale: Bool?
    var id: String { date }
}

struct Account: Decodable, Identifiable {
    let id: String
    let name: String
    let currency: String
    let balance: String
    let kind: String?
    let value: String?
    let gain: String?
    let share: String?

    /// Report value in EUR including holdings; older servers only send the cash balance.
    var display: String { value.map { money($0) } ?? money(balance, currency: currency) }
    /// Investments are judged by gain, everything else by the sign of its value.
    var sign: Sign { Sign(gain ?? value ?? balance) }
}

struct Budget: Decodable {
    let category: String
    let limit: String
    let spent: String

    var left: Decimal { (decimal(limit) ?? 0) - (decimal(spent) ?? 0) }
}

struct Goal: Decodable {
    let name: String
    let target: String
    let saved: String
}

struct History: Decodable {
    let transactions: [Transaction]?
}

struct Transaction: Decodable, Identifiable {
    let id: String
    let date: String
    let account: String
    let kind: String
    let amount: String
    let category: String
    let note: String
    let currency: String?
}

enum EntryKind: String, Codable, CaseIterable {
    case expense, income
}

struct Entry: Encodable {
    let date: String
    let account: String
    let kind: EntryKind
    let amount: String
    let category: String
    let note: String
    let id: String

    init?(date: Date, account: String, kind: EntryKind, amount: String, category: String, note: String) {
        let value = amount.trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: ",", with: ".")
        let category = category.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !account.isEmpty, !category.isEmpty, category.utf8.count <= 100, note.utf8.count <= 500,
              value.wholeMatch(of: #/[0-9]{1,18}(\.[0-9]{1,12})?/#) != nil,
              value.contains(where: { $0 >= "1" && $0 <= "9" }) else { return nil }
        self.date = bookingDate(date)
        self.account = account
        self.kind = kind
        let normalized = value.drop(while: { $0 == "0" })
        self.amount = normalized.first == "." ? "0" + normalized : String(normalized)
        self.category = category
        self.note = note
        self.id = UUID().uuidString.lowercased()
    }
}

func bookingDate(_ date: Date) -> String {
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    formatter.calendar = Calendar(identifier: .gregorian)
    formatter.timeZone = .current
    formatter.dateFormat = "yyyy-MM-dd"
    return formatter.string(from: date)
}

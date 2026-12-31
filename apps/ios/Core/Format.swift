import Foundation

private let posix = Locale(identifier: "en_US_POSIX")

/// Parses the server's exact decimal strings independently of the user's locale.
func decimal(_ value: String) -> Decimal? {
    Decimal(string: value.trimmingCharacters(in: .whitespaces), locale: posix)
}

/// Whether a figure is good news (up) or bad news (down); drives the accent color.
enum Sign: Equatable {
    case up, down

    init(_ value: String?) {
        self.init(value.flatMap(decimal) ?? 0)
    }

    init(_ value: Decimal) {
        self = value < 0 ? .down : .up
    }
}

func money(_ value: String, currency: String = "EUR", locale: Locale = .current) -> String {
    guard let amount = decimal(value) else { return "\(value) \(currency)" }
    return money(amount, currency: currency, locale: locale)
}

func money(_ amount: Decimal, currency: String = "EUR", locale: Locale = .current) -> String {
    amount.formatted(.currency(code: currency).locale(locale))
}

/// Always shows the direction, with a true minus sign, so color is never the only signal.
func signedMoney(_ value: String, currency: String = "EUR", locale: Locale = .current) -> String {
    guard let amount = decimal(value) else { return value }
    return (amount < 0 ? "−" : "+") + money(abs(amount), currency: currency, locale: locale)
}

private let outgoing: Set<String> = ["expense", "buy", "fee", "tax", "transfer-out", "adjust-down"]

extension Transaction {
    var isOutgoing: Bool { outgoing.contains(kind) }
}

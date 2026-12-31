import Charts
import CoreText
import SwiftUI
import UIKit

/// Tokens from docs/design-language.md, adapted to native iOS 26 (Liquid Glass).
enum Theme {
    static let canvas = dynamic(light: 0xF2EFE7, dark: 0x050507)
    static let ink = dynamic(light: 0x0A0A0F, dark: 0xF2EFE7)
    static let up = dynamic(light: 0x1B7A52, dark: 0x6FE2B6)
    static let down = dynamic(light: 0xC0362C, dark: 0xFF7D6E)
    static let violet = dynamic(light: 0x3B3FD0, dark: 0xB4B7FF)
    static let stale = dynamic(light: 0xB87514, dark: 0xF4BE6A)
    static let glowBlue = Color(uiColor: UIColor { traits in
        UIColor(red: 26 / 255, green: 53 / 255, blue: 1, alpha: traits.userInterfaceStyle == .dark ? 0.32 : 0.12)
    })
    static let panelRadius: CGFloat = 32
    static let calloutRadius: CGFloat = 18

    static func accent(_ sign: Sign) -> Color { sign == .down ? down : up }

    private static func dynamic(light: UInt32, dark: UInt32) -> Color {
        Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? uiColor(dark) : uiColor(light) })
    }

    static func uiColor(_ hex: UInt32, alpha: CGFloat = 1) -> UIColor {
        UIColor(red: CGFloat(hex >> 16 & 0xFF) / 255, green: CGFloat(hex >> 8 & 0xFF) / 255,
                blue: CGFloat(hex & 0xFF) / 255, alpha: alpha)
    }

    /// Onest is a variable font (wght 100–900); pick the weight through its axis.
    static func displayFont(size: CGFloat, weight: CGFloat, style: UIFont.TextStyle) -> UIFont {
        let wght = 0x7767_6874 // 'wght'
        let descriptor = UIFontDescriptor(fontAttributes: [
            .name: "Onest-Regular",
            UIFontDescriptor.AttributeName(rawValue: kCTFontVariationAttribute as String): [wght: weight],
        ])
        var font = UIFont(descriptor: descriptor, size: size)
        if font.familyName != "Onest" {
            font = .systemFont(ofSize: size, weight: weight >= 850 ? .black : weight >= 750 ? .heavy : .bold)
        }
        return UIFontMetrics(forTextStyle: style).scaledFont(for: font)
    }

    /// Large titles and inline titles use the display face; the segmented control gets a cream active segment.
    static func applyAppearance() {
        let navigation = UINavigationBarAppearance()
        navigation.configureWithTransparentBackground()
        let large = displayFont(size: 34, weight: 800, style: .largeTitle)
        let inline = displayFont(size: 17, weight: 750, style: .headline)
        navigation.largeTitleTextAttributes = [.font: large, .kern: -0.045 * large.pointSize]
        navigation.titleTextAttributes = [.font: inline, .kern: -0.02 * inline.pointSize]
        UINavigationBar.appearance().standardAppearance = navigation
        UINavigationBar.appearance().scrollEdgeAppearance = navigation

        let segments = UISegmentedControl.appearance()
        segments.selectedSegmentTintColor = UIColor(ink)
        segments.setTitleTextAttributes([.foregroundColor: UIColor(canvas)], for: .selected)
    }
}

extension View {
    /// Display type: heavy weight with tight negative tracking, as in the web hero figures.
    func display(_ size: CGFloat, weight: CGFloat = 800, tracking: CGFloat = -0.045,
                 style: UIFont.TextStyle = .title1) -> some View {
        font(Font(Theme.displayFont(size: size, weight: weight, style: style)))
            .tracking(tracking * size)
    }

    /// Glass panel: Liquid Glass with an optional semantic tint, large concentric radius.
    func panel(tint: Color? = nil) -> some View {
        frame(maxWidth: .infinity, alignment: .leading)
            .padding(22)
            .glassEffect(tint.map { Glass.regular.tint($0) } ?? .regular,
                         in: .rect(cornerRadius: Theme.panelRadius))
    }
}

/// Near-black canvas lit by a blue glow top-left and an accent glow top-right.
struct Backdrop: View {
    var sign = Sign.up

    var body: some View {
        ZStack {
            Theme.canvas
            RadialGradient(colors: [Theme.glowBlue, .clear], center: .topLeading, startRadius: 0, endRadius: 420)
            RadialGradient(colors: [Theme.accent(sign).opacity(0.22), .clear], center: .topTrailing,
                           startRadius: 0, endRadius: 380)
        }
        .ignoresSafeArea()
        .accessibilityHidden(true)
    }
}

struct PanelHeader<Trailing: View>: View {
    let title: String
    var detail: String?
    @ViewBuilder var trailing: Trailing

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title).display(19, tracking: -0.03, style: .headline)
                if let detail { Text(detail).font(.footnote).foregroundStyle(.secondary) }
            }
            Spacer(minLength: 12)
            trailing
        }
    }
}

extension PanelHeader where Trailing == EmptyView {
    init(title: String, detail: String? = nil) {
        self.init(title: title, detail: detail) { EmptyView() }
    }
}

/// 38pt circle with a tint of the row's accent.
struct IconChip: View {
    let symbol: String
    var color: Color = Theme.up

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: 16, weight: .semibold))
            .foregroundStyle(color)
            .frame(width: 38, height: 38)
            .background(color.opacity(0.14), in: .circle)
            .accessibilityHidden(true)
    }
}

/// `[chip] [title + meta] … [value / signed delta]`
struct ValueRow: View {
    let symbol: String
    let title: String
    let meta: String
    let value: String
    var delta: String?
    var sign = Sign.up

    var body: some View {
        HStack(spacing: 12) {
            IconChip(symbol: symbol, color: Theme.accent(sign))
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.body.weight(.semibold)).lineLimit(2)
                Text(meta).font(.footnote).foregroundStyle(.secondary).lineLimit(2)
            }
            Spacer(minLength: 8)
            VStack(alignment: .trailing, spacing: 2) {
                Text(value).font(.body.weight(.semibold)).monospacedDigit()
                    .foregroundStyle(sign == .down ? Theme.down : Theme.ink)
                if let delta {
                    Text(delta).font(.footnote.weight(.semibold)).monospacedDigit()
                        .foregroundStyle(Theme.accent(sign))
                }
            }
        }
        .padding(.vertical, 6)
        .accessibilityElement(children: .combine)
    }
}

struct Callout: View {
    let text: String
    var symbol = "exclamationmark.triangle"
    var color = Theme.stale

    var body: some View {
        Label(text, systemImage: symbol)
            .font(.subheadline)
            .foregroundStyle(color)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(color.opacity(0.12), in: .rect(cornerRadius: Theme.calloutRadius))
            .overlay(RoundedRectangle(cornerRadius: Theme.calloutRadius).strokeBorder(color.opacity(0.25)))
    }
}

/// Smooth accent line with a fading area; stale points are marked in amber.
struct WorthChart: View {
    let points: [Point]
    let sign: Sign

    private func value(_ point: Point) -> Double { NSDecimalNumber(decimal: decimal(point.worth) ?? 0).doubleValue }
    private func day(_ point: Point) -> Date {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        return formatter.date(from: point.date) ?? .now
    }

    var body: some View {
        let accent = Theme.accent(sign)
        Chart(points) { point in
            AreaMark(x: .value("Date", day(point)), y: .value("Net worth", value(point)))
                .interpolationMethod(.catmullRom)
                .foregroundStyle(LinearGradient(colors: [accent.opacity(0.35), accent.opacity(0)],
                                                startPoint: .top, endPoint: .bottom))
            LineMark(x: .value("Date", day(point)), y: .value("Net worth", value(point)))
                .interpolationMethod(.catmullRom)
                .lineStyle(StrokeStyle(lineWidth: 2.5, lineCap: .round))
                .foregroundStyle(accent)
            PointMark(x: .value("Date", day(point)), y: .value("Net worth", value(point)))
                .symbolSize(point.id == points.last?.id ? 60 : 28)
                .foregroundStyle(point.stale == true ? Theme.stale : accent)
                .accessibilityLabel(point.date)
                .accessibilityValue(money(point.worth) + (point.incomplete == true ? ", incomplete" : point.stale == true ? ", stale" : ""))
        }
        .chartYAxis(.hidden)
        .chartYScale(domain: .automatic(includesZero: false))
        .chartXAxis {
            AxisMarks(values: .stride(by: .month)) { _ in
                AxisGridLine(stroke: StrokeStyle(lineWidth: 1, dash: [4, 5])).foregroundStyle(.secondary.opacity(0.4))
                AxisValueLabel(format: .dateTime.month(.abbreviated))
            }
        }
        .frame(height: 150)
    }
}

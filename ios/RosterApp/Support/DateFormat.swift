import Foundation

/// Zeitangaben des Servers (RFC 3339, Go liefert bis zu 9 Nachkommastellen) lesbar machen.
enum DateFormat {
    private static let withFraction: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()
    private static let plain: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()
    private static let relative: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.locale = Locale(identifier: "de_DE")
        f.unitsStyle = .full
        return f
    }()

    /// Liest einen Server-Zeitstempel; kürzt Nachkommastellen auf Millisekunden, weil
    /// ISO8601DateFormatter mehr als drei nicht versteht.
    static func parse(_ s: String) -> Date? {
        var str = s
        if let dot = str.firstIndex(of: "."),
           let end = str[dot...].firstIndex(where: { $0 == "Z" || $0 == "+" || $0 == "-" }) {
            let digits = str[str.index(after: dot)..<end]
            str.replaceSubrange(str.index(after: dot)..<end, with: String(digits.prefix(3)))
        }
        return withFraction.date(from: str) ?? plain.date(from: str)
    }

    /// „vor 2 Minuten“; unlesbare Werte kommen unverändert zurück.
    static func relativeText(_ s: String) -> String {
        guard let d = parse(s) else { return s }
        return relative.localizedString(for: d, relativeTo: Date())
    }
}

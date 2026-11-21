public enum Scalar {
    nonisolated(unsafe) private static var value: UInt64 = 0

    public static func hash(_ text: String) -> UInt64 {
        text.utf8.reduce(14695981039346656037) { ($0 ^ UInt64($1)) &* 1099511628211 }
    }

    public static func store(_ word: UInt64) {
        value = word
    }

    public static func load() -> UInt64 {
        value
    }
}

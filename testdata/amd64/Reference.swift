import ScalarFixture

let strings = ["", "123456789012345", "1234567890123456", "café 🍎",
               "æ🍎\u{0000} café with a longer tail", String(repeating: "🍎", count: 300)]
for text in strings {
    let word = Scalar.hash(text)
    print(word)
    Scalar.store(word ^ UInt64.max)
    print(Scalar.load())
}

// F0 CryptoKit selection oracle: HMAC-SHA256 over a fixed key and message.
//
// This file is the baseline Swift program for scenario CK-F0-1 in
// docs/specs/f0-apple-selection-2026-08-14.md. It is a development oracle:
// it proves ABI behavior and is never linked, loaded, embedded, or copied
// into a production consumer.
//
// Output is deterministic and is pinned by the F0 selection manifest
// (swiftgen/testdata/f0/f0-selection.json): the HMAC hex, the SHA-256 hex,
// and the five boolean controls must be byte-identical across runs.
import CryptoKit
import Foundation

func hexData(_ data: Data) -> String {
    data.map { String(format: "%02x", $0) }.joined()
}

// Fixed 32-byte key: 0x00 ... 0x1f.
let keyBytes = (0..<32).map { UInt8($0) }
let key = SymmetricKey(data: keyBytes)

// Fixed message. The SHA-256 of this message is cross-checked against an
// independent implementation in the F0 document.
let message = Data("swiftgo f0 cryptokit hmac scenario".utf8)

// Value-heavy path: static generic authenticationCode, non-trivial
// HashedAuthenticationCode value, buffer conversion to hex.
let mac = HMAC<SHA256>.authenticationCode(for: message, using: key)
print("mac.hex=\(hexData(Data(mac)))")
print("mac.byteCount=\(mac.byteCount)")

// Round trip: isValidAuthenticationCode over the same message must be true.
let valid = HMAC<SHA256>.isValidAuthenticationCode(mac, authenticating: message, using: key)
print("valid=\(valid)")

// Wrong-message control must be false.
let wrong = HMAC<SHA256>.isValidAuthenticationCode(mac, authenticating: Data("other".utf8), using: key)
print("wrongMessageValid=\(wrong)")

// Independent digest of the same message pins hashing determinism against a
// published vector.
let digest = SHA256.hash(data: message)
print("sha256.hex=\(hexData(Data(digest)))")

// Incremental path over the same bytes must equal the one-shot digest.
var incremental = SHA256()
incremental.update(data: message)
let incDigest = incremental.finalize()
print("incrementalEqual=\(incDigest == digest)")

// Key material round trip: a key rebuilt from the same bytes must produce the
// same MAC (SymmetricKey value semantics) and must equal the original key.
let rebuilt = SymmetricKey(data: Data(keyBytes))
let mac2 = HMAC<SHA256>.authenticationCode(for: message, using: rebuilt)
print("keyRoundTripEqual=\(mac2 == mac)")
print("keyEqual=\(rebuilt == key)")

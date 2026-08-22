import CryptoKit

@inline(never)
public func p256Signing(_ compact: Bool) -> String {
    P256.Signing.PrivateKey(compactRepresentable: compact).pemRepresentation
}

@inline(never)
public func p256KeyAgreement(_ compact: Bool) -> String {
    P256.KeyAgreement.PrivateKey(compactRepresentable: compact).pemRepresentation
}

@inline(never)
public func p384Signing(_ compact: Bool) -> String {
    P384.Signing.PrivateKey(compactRepresentable: compact).pemRepresentation
}

@inline(never)
public func p384KeyAgreement(_ compact: Bool) -> String {
    P384.KeyAgreement.PrivateKey(compactRepresentable: compact).pemRepresentation
}

@inline(never)
public func p521Signing(_ compact: Bool) -> String {
    P521.Signing.PrivateKey(compactRepresentable: compact).pemRepresentation
}

@inline(never)
public func p521KeyAgreement(_ compact: Bool) -> String {
    P521.KeyAgreement.PrivateKey(compactRepresentable: compact).pemRepresentation
}

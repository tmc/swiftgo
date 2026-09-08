//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

const cryptoKitLibrary = "/System/Library/Frameworks/CryptoKit.framework/CryptoKit"

// What the value chain moves on CryptoKit, frozen as identities and symbols.
// Each map was measured when its slice landed by naming the type in the
// opt-in list that admission by shape replaced: K2 and K3 for the SHA-2
// hashers, K4 for SHA-3, K5 for the nested Insecure hashers, K6 for
// HPKE.Ciphersuite and K7 for the six NIST private keys, the last after
// trying each of the other 85 candidate parents and finding that none moved
// anything. The lever is now the sole-cause knob, and the delta it measures
// is every map at once and nothing else.
var (
	// ownedDescriptionValueChainGains are K8's eight
	// (docs/specs/owned-value-props-2026-09-03.md): the description getter
	// of each init-less Digest struct the chain hands back as an owned
	// value, bound through a receiver-property getter plan on the value's
	// own storage.
	ownedDescriptionValueChainGains = map[string][]string{
		"CryptoKit.SHA256Digest.description.getter":        {"$s9CryptoKit12SHA256DigestV11descriptionSSvg"},
		"CryptoKit.SHA384Digest.description.getter":        {"$s9CryptoKit12SHA384DigestV11descriptionSSvg"},
		"CryptoKit.SHA512Digest.description.getter":        {"$s9CryptoKit12SHA512DigestV11descriptionSSvg"},
		"CryptoKit.Insecure.SHA1Digest.description.getter": {"$s9CryptoKit8InsecureO10SHA1DigestV11descriptionSSvg"},
		"CryptoKit.Insecure.MD5Digest.description.getter":  {"$s9CryptoKit8InsecureO9MD5DigestV11descriptionSSvg"},
		"CryptoKit.SHA3_256Digest.description.getter":      {"$s9CryptoKit14SHA3_256DigestV11descriptionSSvg"},
		"CryptoKit.SHA3_384Digest.description.getter":      {"$s9CryptoKit14SHA3_384DigestV11descriptionSSvg"},
		"CryptoKit.SHA3_512Digest.description.getter":      {"$s9CryptoKit14SHA3_512DigestV11descriptionSSvg"},
	}
	// ownedHashValueValueChainGains are the hashValue getter of each of the
	// same eight init-less Digest structs, bound once hashValue stopped
	// being refused as an owned value property. They are emitted and their
	// getters resolve, but no bound call constructs a digest value, so
	// nothing compares them to Swift yet: bound, not witnessed.
	ownedHashValueValueChainGains = map[string][]string{
		"CryptoKit.SHA256Digest.hashValue.getter":        {"$s9CryptoKit12SHA256DigestV9hashValueSivg"},
		"CryptoKit.SHA384Digest.hashValue.getter":        {"$s9CryptoKit12SHA384DigestV9hashValueSivg"},
		"CryptoKit.SHA512Digest.hashValue.getter":        {"$s9CryptoKit12SHA512DigestV9hashValueSivg"},
		"CryptoKit.Insecure.SHA1Digest.hashValue.getter": {"$s9CryptoKit8InsecureO10SHA1DigestV9hashValueSivg"},
		"CryptoKit.Insecure.MD5Digest.hashValue.getter":  {"$s9CryptoKit8InsecureO9MD5DigestV9hashValueSivg"},
		"CryptoKit.SHA3_256Digest.hashValue.getter":      {"$s9CryptoKit14SHA3_256DigestV9hashValueSivg"},
		"CryptoKit.SHA3_384Digest.hashValue.getter":      {"$s9CryptoKit14SHA3_384DigestV9hashValueSivg"},
		"CryptoKit.SHA3_512Digest.hashValue.getter":      {"$s9CryptoKit14SHA3_512DigestV9hashValueSivg"},
	}
	sha2ValueChainGains = map[string][]string{
		"CryptoKit.SHA256.init()": {"$s9CryptoKit6SHA256VACycfC"},
		"CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit6SHA256V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest":                       {"$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF"},
		"CryptoKit.SHA384.init()":                                                  {"$s9CryptoKit6SHA384VACycfC"},
		"CryptoKit.SHA384.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit6SHA384V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA384.finalize->CryptoKit.SHA384.Digest":                       {"$s9CryptoKit6SHA384V8finalizeAA0C6DigestVyF"},
		"CryptoKit.SHA512.init()":                                                  {"$s9CryptoKit6SHA512VACycfC"},
		"CryptoKit.SHA512.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit6SHA512V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA512.finalize->CryptoKit.SHA512.Digest":                       {"$s9CryptoKit6SHA512V8finalizeAA0C6DigestVyF"},
	}
	sha3ValueChainGains = map[string][]string{
		"CryptoKit.SHA3_256.init()": {"$s9CryptoKit8SHA3_256VACycfC"},
		"CryptoKit.SHA3_256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit8SHA3_256V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA3_256.finalize->CryptoKit.SHA3_256.Digest":                     {"$s9CryptoKit8SHA3_256V8finalizeAA0C10_256DigestVyF"},
		"CryptoKit.SHA3_384.init()":                                                  {"$s9CryptoKit8SHA3_384VACycfC"},
		"CryptoKit.SHA3_384.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit8SHA3_384V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA3_384.finalize->CryptoKit.SHA3_384.Digest":                     {"$s9CryptoKit8SHA3_384V8finalizeAA0C10_384DigestVyF"},
		"CryptoKit.SHA3_512.init()":                                                  {"$s9CryptoKit8SHA3_512VACycfC"},
		"CryptoKit.SHA3_512.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit8SHA3_512V6update13bufferPointerySW_tF"},
		"CryptoKit.SHA3_512.finalize->CryptoKit.SHA3_512.Digest":                     {"$s9CryptoKit8SHA3_512V8finalizeAA0C10_512DigestVyF"},
	}
)

var insecureValueChainGains = map[string][]string{
	"CryptoKit.Insecure.SHA1.blockByteCount.getter":                                   {"$s9CryptoKit8InsecureO4SHA1V14blockByteCountSivgZ"},
	"CryptoKit.Insecure.SHA1.byteCount.getter":                                        {"$s9CryptoKit8InsecureO4SHA1V9byteCountSivgZ"},
	"CryptoKit.Insecure.SHA1.init()":                                                  {"$s9CryptoKit8InsecureO4SHA1VAEycfC"},
	"CryptoKit.Insecure.SHA1.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit8InsecureO4SHA1V6update13bufferPointerySW_tF"},
	"CryptoKit.Insecure.SHA1.finalize->CryptoKit.Insecure.SHA1.Digest":                {"$s9CryptoKit8InsecureO4SHA1V8finalizeAC0D6DigestVyF"},
	"CryptoKit.Insecure.MD5.blockByteCount.getter":                                    {"$s9CryptoKit8InsecureO3MD5V14blockByteCountSivgZ"},
	"CryptoKit.Insecure.MD5.byteCount.getter":                                         {"$s9CryptoKit8InsecureO3MD5V9byteCountSivgZ"},
	"CryptoKit.Insecure.MD5.init()":                                                   {"$s9CryptoKit8InsecureO3MD5VAEycfC"},
	"CryptoKit.Insecure.MD5.update:bufferPointer=Swift.UnsafeRawBufferPointer#false":  {"$s9CryptoKit8InsecureO3MD5V6update13bufferPointerySW_tF"},
	"CryptoKit.Insecure.MD5.finalize->CryptoKit.Insecure.MD5.Digest":                  {"$s9CryptoKit8InsecureO3MD5V8finalizeAC0D6DigestVyF"},
	"CryptoKit.Insecure.SHA1Digest.byteCount.getter":                                  {"$s9CryptoKit8InsecureO10SHA1DigestV9byteCountSivgZ"},
	"CryptoKit.Insecure.MD5Digest.byteCount.getter":                                   {"$s9CryptoKit8InsecureO9MD5DigestV9byteCountSivgZ"},
}

var hpkeCiphersuiteValueChainGains = map[string][]string{
	"CryptoKit.HPKE.Ciphersuite.P256_SHA256_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P256_SHA256_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.P384_SHA384_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P384_SHA384_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.P521_SHA512_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P521_SHA512_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.Curve25519_SHA256_ChachaPoly.getter":           {"$s9CryptoKit4HPKEO11CiphersuiteV28Curve25519_SHA256_ChachaPolyAEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.XWingMLKEM768X25519_SHA256_AES_GCM_256.getter": {"$s9CryptoKit4HPKEO11CiphersuiteV38XWingMLKEM768X25519_SHA256_AES_GCM_256AEvgZ"},
}

// curve25519PrivateKeyValueChainGains is what the owned-value property getter
// slice added on top of the maps above. The Curve25519 PrivateKey types have
// no `pemRepresentation` and no compactRepresentable initializer, so before
// this slice they had no bound member at all and the chain moved nothing for
// them. `publicKey` is a getter-only property whose type is the same-module
// resilient PublicKey struct, so it answers through the x8 indirect-result
// register into caller storage sized from PublicKey's value witness table.
// init() came with it: the property is what makes the generator build a
// receiver wrapper for PrivateKey, and the initializer had nowhere to land
// before that. The six NIST PrivateKey types gained only the getter, added to
// their maps above, because they already had a wrapper.
var curve25519PrivateKeyValueChainGains = map[string]map[string][]string{
	"Curve25519.KeyAgreement.PrivateKey": {
		"CryptoKit.Curve25519.KeyAgreement.PrivateKey.init()":           {"$s9CryptoKit10Curve25519O12KeyAgreementO07PrivateD0VAGycfC"},
		"CryptoKit.Curve25519.KeyAgreement.PrivateKey.publicKey.getter": {"$s9CryptoKit10Curve25519O12KeyAgreementO07PrivateD0V06publicD0AE06PublicD0Vvg"},
	},
	"Curve25519.Signing.PrivateKey": {
		"CryptoKit.Curve25519.Signing.PrivateKey.init()":           {"$s9CryptoKit10Curve25519O7SigningO10PrivateKeyVAGycfC"},
		"CryptoKit.Curve25519.Signing.PrivateKey.publicKey.getter": {"$s9CryptoKit10Curve25519O7SigningO10PrivateKeyV06publicF0AE06PublicF0Vvg"},
	},
}

var nistPrivateKeyValueChainGains = map[string]map[string][]string{
	"P256.KeyAgreement.PrivateKey": {
		"CryptoKit.P256.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P256.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
		"CryptoKit.P256.KeyAgreement.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V06publicD0AE06PublicD0Vvg"},
	},
	"P256.Signing.PrivateKey": {
		"CryptoKit.P256.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P256O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P256.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P256O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
		"CryptoKit.P256.Signing.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P256O7SigningO10PrivateKeyV06publicF0AE06PublicF0Vvg"},
	},
	"P384.KeyAgreement.PrivateKey": {
		"CryptoKit.P384.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P384.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
		"CryptoKit.P384.KeyAgreement.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V06publicD0AE06PublicD0Vvg"},
	},
	"P384.Signing.PrivateKey": {
		"CryptoKit.P384.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P384O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P384.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P384O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
		"CryptoKit.P384.Signing.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P384O7SigningO10PrivateKeyV06publicF0AE06PublicF0Vvg"},
	},
	"P521.KeyAgreement.PrivateKey": {
		"CryptoKit.P521.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P521.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
		"CryptoKit.P521.KeyAgreement.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V06publicD0AE06PublicD0Vvg"},
	},
	"P521.Signing.PrivateKey": {
		"CryptoKit.P521.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P521O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P521.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P521O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
		"CryptoKit.P521.Signing.PrivateKey.publicKey.getter":                       {"$s9CryptoKit4P521O7SigningO10PrivateKeyV06publicF0AE06PublicF0Vvg"},
	},
}

// postQuantumThrowingInitValueChainGains are the eight declarations that
// only the merged tree binds: the throwing init() on each ML-DSA and
// ML-KEM private key needs the throwing-initializer slice, and its publicKey
// getter needs the owned-value property slice and the wrapper that init
// causes to be built. Neither slice showed them alone.
var postQuantumThrowingInitValueChainGains = map[string][]string{
	"CryptoKit.MLDSA65.PrivateKey.init()":             {"$s9CryptoKit7MLDSA65O10PrivateKeyVAEyKcfC"},
	"CryptoKit.MLDSA65.PrivateKey.publicKey.getter":   {"$s9CryptoKit7MLDSA65O10PrivateKeyV06publicE0AC06PublicE0Vvg"},
	"CryptoKit.MLDSA87.PrivateKey.init()":             {"$s9CryptoKit7MLDSA87O10PrivateKeyVAEyKcfC"},
	"CryptoKit.MLDSA87.PrivateKey.publicKey.getter":   {"$s9CryptoKit7MLDSA87O10PrivateKeyV06publicE0AC06PublicE0Vvg"},
	"CryptoKit.MLKEM1024.PrivateKey.init()":           {"$s9CryptoKit9MLKEM1024O10PrivateKeyVAEyKcfC"},
	"CryptoKit.MLKEM1024.PrivateKey.publicKey.getter": {"$s9CryptoKit9MLKEM1024O10PrivateKeyV06publicE0AC06PublicE0Vvg"},
	"CryptoKit.MLKEM768.PrivateKey.init()":            {"$s9CryptoKit8MLKEM768O10PrivateKeyVAEyKcfC"},
	"CryptoKit.MLKEM768.PrivateKey.publicKey.getter":  {"$s9CryptoKit8MLKEM768O10PrivateKeyV06publicE0AC06PublicE0Vvg"},
}

// throwingInitValueChainGains are the eighteen declarations admitted by the
// throwing-initializer measurement (docs/specs/abi-edge-throwing-init-
// 2026-09-02.md): init(pemRepresentation:) on every NIST key and the
// pemRepresentation getter on every public key (the private keys' getters
// were frozen above when their wrappers were first built).
var throwingInitValueChainGains = map[string][]string{
	"CryptoKit.P256.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)": {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P256.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":  {"$s9CryptoKit4P256O12KeyAgreementO06PublicD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P256.KeyAgreement.PublicKey.pemRepresentation.getter":               {"$s9CryptoKit4P256O12KeyAgreementO06PublicD0V17pemRepresentationSSvg"},
	"CryptoKit.P256.Signing.PrivateKey.init(pemRepresentation: Swift.String)":      {"$s9CryptoKit4P256O7SigningO10PrivateKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P256.Signing.PublicKey.init(pemRepresentation: Swift.String)":       {"$s9CryptoKit4P256O7SigningO9PublicKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P256.Signing.PublicKey.pemRepresentation.getter":                    {"$s9CryptoKit4P256O7SigningO9PublicKeyV17pemRepresentationSSvg"},
	"CryptoKit.P384.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)": {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P384.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":  {"$s9CryptoKit4P384O12KeyAgreementO06PublicD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P384.KeyAgreement.PublicKey.pemRepresentation.getter":               {"$s9CryptoKit4P384O12KeyAgreementO06PublicD0V17pemRepresentationSSvg"},
	"CryptoKit.P384.Signing.PrivateKey.init(pemRepresentation: Swift.String)":      {"$s9CryptoKit4P384O7SigningO10PrivateKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P384.Signing.PublicKey.init(pemRepresentation: Swift.String)":       {"$s9CryptoKit4P384O7SigningO9PublicKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P384.Signing.PublicKey.pemRepresentation.getter":                    {"$s9CryptoKit4P384O7SigningO9PublicKeyV17pemRepresentationSSvg"},
	"CryptoKit.P521.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)": {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P521.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":  {"$s9CryptoKit4P521O12KeyAgreementO06PublicD0V17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P521.KeyAgreement.PublicKey.pemRepresentation.getter":               {"$s9CryptoKit4P521O12KeyAgreementO06PublicD0V17pemRepresentationSSvg"},
	"CryptoKit.P521.Signing.PrivateKey.init(pemRepresentation: Swift.String)":      {"$s9CryptoKit4P521O7SigningO10PrivateKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P521.Signing.PublicKey.init(pemRepresentation: Swift.String)":       {"$s9CryptoKit4P521O7SigningO9PublicKeyV17pemRepresentationAGSS_tKcfC"},
	"CryptoKit.P521.Signing.PublicKey.pemRepresentation.getter":                    {"$s9CryptoKit4P521O7SigningO9PublicKeyV17pemRepresentationSSvg"},
}

// TestCryptoKitValueChainMovesExactlyTheMeasuredDeclarations turns the chain
// off with its sole-cause knob and requires the movement to be exactly the
// frozen maps: every declaration K2 through K7 measured, and no other. The
// K7 search over 91 candidate parents is what the exact delta stands in for:
// with admission by shape every resilient struct in the module is admitted
// at once, so any parent that moved something the search did not find would
// show up here as an identity no map names.
// boundWithoutChain names the frozen gains that the main-pi-session merge
// binds with chains off as well as on. It removed the NestedInExtension skip
// from receiverBindings, so a NIST key nominal nested in an extension goes
// through ordinary receiver admission: its compactRepresentable initializer,
// its throwing init(pemRepresentation:) and its pemRepresentation getter
// bind as plain receiver members. They stay in the maps above because those
// record the symbols each slice measured; here they are taken out of the
// chain delta and asserted present in the chain-off set instead.
var boundWithoutChain = map[string]bool{
	"CryptoKit.P256.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": true,
	"CryptoKit.P256.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)":  true,
	"CryptoKit.P256.KeyAgreement.PrivateKey.pemRepresentation.getter":               true,
	"CryptoKit.P256.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":   true,
	"CryptoKit.P256.KeyAgreement.PublicKey.pemRepresentation.getter":                true,
	"CryptoKit.P256.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      true,
	"CryptoKit.P256.Signing.PrivateKey.init(pemRepresentation: Swift.String)":       true,
	"CryptoKit.P256.Signing.PrivateKey.pemRepresentation.getter":                    true,
	"CryptoKit.P256.Signing.PublicKey.init(pemRepresentation: Swift.String)":        true,
	"CryptoKit.P256.Signing.PublicKey.pemRepresentation.getter":                     true,
	"CryptoKit.P384.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": true,
	"CryptoKit.P384.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)":  true,
	"CryptoKit.P384.KeyAgreement.PrivateKey.pemRepresentation.getter":               true,
	"CryptoKit.P384.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":   true,
	"CryptoKit.P384.KeyAgreement.PublicKey.pemRepresentation.getter":                true,
	"CryptoKit.P384.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      true,
	"CryptoKit.P384.Signing.PrivateKey.init(pemRepresentation: Swift.String)":       true,
	"CryptoKit.P384.Signing.PrivateKey.pemRepresentation.getter":                    true,
	"CryptoKit.P384.Signing.PublicKey.init(pemRepresentation: Swift.String)":        true,
	"CryptoKit.P384.Signing.PublicKey.pemRepresentation.getter":                     true,
	"CryptoKit.P521.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": true,
	"CryptoKit.P521.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)":  true,
	"CryptoKit.P521.KeyAgreement.PrivateKey.pemRepresentation.getter":               true,
	"CryptoKit.P521.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)":   true,
	"CryptoKit.P521.KeyAgreement.PublicKey.pemRepresentation.getter":                true,
	"CryptoKit.P521.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      true,
	"CryptoKit.P521.Signing.PrivateKey.init(pemRepresentation: Swift.String)":       true,
	"CryptoKit.P521.Signing.PrivateKey.pemRepresentation.getter":                    true,
	"CryptoKit.P521.Signing.PublicKey.init(pemRepresentation: Swift.String)":        true,
	"CryptoKit.P521.Signing.PublicKey.pemRepresentation.getter":                     true,
}

func TestCryptoKitValueChainMovesExactlyTheMeasuredDeclarations(t *testing.T) {
	sdk, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	iface := filepath.Join(strings.TrimSpace(string(sdk)), "System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "CryptoKit"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor("CryptoKit", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage(cryptoKitLibrary)
	if err != nil {
		t.Fatal(err)
	}
	generate := func(off bool) *Result {
		t.Helper()
		g := Generator{
			Module: "CryptoKit", Package: "cryptokit", Library: cryptoKitLibrary,
			Interface: iface, Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
			Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
			Probe: probe, valueChainsOff: off, skipSoleMetrics: true,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	// K2 measured 19 accepted before the first chain was admitted; the
	// admissions since — property lowering, static getters, nested stored
	// receivers — raised what CryptoKit binds without any chain to 24.
	//
	// Chain-off is unchanged at 24 by the owned-value property getter
	// slice, and that is the point: ownedValuePropertyBinding refuses
	// unless the receiver is a value chain, so every declaration it moved
	// is inside this gate's delta and none of it leaks into the baseline.
	// Chain-on went 71 -> 81; the ten are the two Curve25519 PrivateKey
	// maps and the six `publicKey` getters added to the NIST maps above.
	//
	// Chain-off 24 -> 54 with the main-pi-session merge, which removed
	// the NestedInExtension skip from receiverBindings: a nominal nested
	// in an extension now goes through ordinary receiver admission, and
	// thirty CryptoKit members bind without any chain.
	off := generate(true)
	requireAccepted(t, "chain off", len(off.Accepted), len(off.Refused), 54)
	// Throwing initializers (docs/specs/abi-edge-throwing-init-2026-09-02.md)
	// added 18 on the chain: twelve init(pemRepresentation:) and six
	// pemRepresentation getters, 71 -> 89 on its own branch. Measured on
	// the integration branch, where the Curve25519 maps and the six
	// publicKey getters already sit: 81 -> 107, the same +18 twice over
	// (12 initializers, 6 getters) plus the 8 that only the merged tree
	// binds: the throwing init(pemRepresentation:) of each NIST key
	// needs both the throwing-init slice and the value-chain receiver.
	// 107 -> 115: K8 (docs/specs/owned-value-props-2026-09-03.md) bound
	// the description getter of each of the eight init-less Digest
	// structs the chain hands back as owned values.
	// 115 -> 123: lifting the hashValue owned-value refusal bound the
	// hashValue getter of those same eight structs. They are bound and
	// their getters resolve, but no bound call constructs a digest value,
	// so no differential row compares them: counted here as emitted, not
	// as witnessed.
	on := generate(false)
	requireAccepted(t, "chain by shape", len(on.Accepted), len(on.Refused), 123)

	want := map[string][]string{}
	merge := func(gains map[string][]string) {
		for identity, symbols := range gains {
			if _, dup := want[identity]; dup {
				t.Fatalf("identity %q is frozen twice", identity)
			}
			if boundWithoutChain[identity] {
				continue
			}
			want[identity] = symbols
		}
	}
	// The thirty identities bound without a chain must be in the
	// chain-off set: a name here that the merge stopped binding would
	// otherwise vanish from both sides of the delta unnoticed.
	offByIdentity := make(map[string]bool, len(off.Accepted))
	for _, a := range off.Accepted {
		offByIdentity[a.Identity] = true
	}
	for identity := range boundWithoutChain {
		if !offByIdentity[identity] {
			t.Errorf("%s is not accepted with chains off; it is frozen as bound by ordinary receiver admission", identity)
		}
	}
	merge(sha2ValueChainGains)
	merge(sha3ValueChainGains)
	merge(insecureValueChainGains)
	merge(hpkeCiphersuiteValueChainGains)
	for _, gains := range nistPrivateKeyValueChainGains {
		merge(gains)
	}
	for _, gains := range curve25519PrivateKeyValueChainGains {
		merge(gains)
	}
	merge(throwingInitValueChainGains)
	merge(postQuantumThrowingInitValueChainGains)
	merge(ownedDescriptionValueChainGains)
	merge(ownedHashValueValueChainGains)
	requireAcceptedDelta(t, off.Accepted, on.Accepted, want)
}

// requireAccepted asserts the accepted count and records the refused count
// without asserting it.
//
// Refused counts the whole module, so it moves with any parser change anywhere
// in CryptoKit; the initDeclAt restore moved it by 100. What this gate
// measures is a delta between two accepted sets, and accepted did not move.
// Pinning refused with a Fatalf aborted the gate before its own subject ran,
// so the delta went unchecked for as long as the pin was stale -- a worse
// outcome than the red it produced, because a clean failure list would have
// hidden it.
func requireAccepted(t *testing.T, what string, accepted, refused, want int) {
	t.Helper()
	if accepted != want {
		t.Fatalf("%s accepted = %d, want %d", what, accepted, want)
	}
	t.Logf("%s refused = %d (recorded, not asserted)", what, refused)
}

func requireAcceptedDelta(t *testing.T, before, after []AcceptedDeclaration, want map[string][]string) {
	t.Helper()
	baseByIndex := acceptedByIndex(before)
	altByIndex := acceptedByIndex(after)
	gained := make(map[string][]string)
	var lost, changed []int
	for index, after := range altByIndex {
		before, ok := baseByIndex[index]
		if !ok {
			gained[after.Identity] = after.Symbols
			continue
		}
		if !reflect.DeepEqual(before.Symbols, after.Symbols) {
			changed = append(changed, index)
		}
	}
	for index := range baseByIndex {
		if _, ok := altByIndex[index]; !ok {
			lost = append(lost, index)
		}
	}
	sort.Ints(lost)
	sort.Ints(changed)
	if len(lost) != 0 || len(changed) != 0 {
		t.Fatalf("the chain lost accepted indices %v and changed symbols at common indices %v", lost, changed)
	}
	if !reflect.DeepEqual(gained, want) {
		var extra, missing []string
		for identity := range gained {
			if _, ok := want[identity]; !ok {
				extra = append(extra, identity+" "+strings.Join(gained[identity], ","))
			}
		}
		for identity := range want {
			if _, ok := gained[identity]; !ok {
				missing = append(missing, identity)
			}
		}
		sort.Strings(extra)
		sort.Strings(missing)
		t.Fatalf("gained %d identities, want %d\nnot frozen:\n  %s\nfrozen but not gained:\n  %s", len(gained), len(want), strings.Join(extra, "\n  "), strings.Join(missing, "\n  "))
	}
}

func acceptedByIndex(in []AcceptedDeclaration) map[int]AcceptedDeclaration {
	out := make(map[int]AcceptedDeclaration, len(in))
	for _, accepted := range in {
		out[accepted.Index] = accepted
	}
	return out
}

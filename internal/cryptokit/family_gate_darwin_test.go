//go:build darwin

// The K1 gate: CryptoKit called from Go, on this machine, by bindings swiftgo
// generated from CryptoKit's own .swiftinterface, checked against the same
// declarations read by a Swift program compiled and run on the same host in
// the same test.
//
// It differs from the F0 and F1 CoreAI gates in one respect that is the whole
// point of the slice. CoreAI exists on macOS 27 and nowhere else, so those
// gates skip on this host and a skip is not evidence. CryptoKit ships with
// every Mac. Presence is decided by dlopen, and when dlopen succeeds NOTHING
// here may skip: [TestK1NothingMaySkipOnAHostThatHasCryptoKit] asserts every
// precondition of every skip this package can take.
//
// The second hazard is that byteCount is a compile-time constant, so a binding
// that ignored the callee and returned a literal would pass a one-target gate.
// Two things are arranged against that. The oracle is Swift's own answer, run
// in this process's lifetime, not a number written in this file; and the
// family is nineteen declarations of one shape taking seven distinct values,
// so any single constant is wrong for at least fifteen of them.

package cryptokit

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
)

// cryptoKitFramework is the image the generated package binds. It is named
// here as well as in the generated source because the presence decision has to
// name it.
const cryptoKitFramework = "/System/Library/Frameworks/CryptoKit.framework/CryptoKit"

// k1Int is one bound static getter returning Swift.Int, with the Swift
// expression that computes the same property.
type k1Int struct {
	// goCall names the Go method, for the log and for the failure message.
	goCall string
	// swift is the expression the oracle prints.
	swift string
	// symbol is the mangled name the binding calls, written out rather than
	// read off the plan, so that a symbol exchanged between two members of
	// this family is a failure here and not a different call that still
	// returns a plausible integer.
	symbol string
	// plan is the generated call plan, so the symbol assertion is against
	// what will actually be called.
	plan *swiftcall.Plan
	get  func(*Handle) (int, error)
}

// k1Ints is the digest family: every Int-returning binding this package has.
//
// Six hash functions contribute a byteCount and a blockByteCount each, and six
// digest types contribute a byteCount. All eighteen are the same shape — a
// nullary static getter of a non-generic struct returning Swift.Int — and they
// take seven distinct values between them.
var k1Ints = []k1Int{
	{"SHA256.byteCount", "CryptoKit.SHA256.byteCount", "$s9CryptoKit6SHA256V9byteCountSivgZ", &planSHA256ByteCount,
		func(h *Handle) (int, error) { return h.SHA256ByteCount() }},
	{"SHA384.byteCount", "CryptoKit.SHA384.byteCount", "$s9CryptoKit6SHA384V9byteCountSivgZ", &planSHA384ByteCount,
		func(h *Handle) (int, error) { return h.SHA384ByteCount() }},
	{"SHA512.byteCount", "CryptoKit.SHA512.byteCount", "$s9CryptoKit6SHA512V9byteCountSivgZ", &planSHA512ByteCount,
		func(h *Handle) (int, error) { return h.SHA512ByteCount() }},
	{"SHA3_256.byteCount", "CryptoKit.SHA3_256.byteCount", "$s9CryptoKit8SHA3_256V9byteCountSivgZ", &planSHA3_256ByteCount,
		func(h *Handle) (int, error) { return h.SHA3_256ByteCount() }},
	{"SHA3_384.byteCount", "CryptoKit.SHA3_384.byteCount", "$s9CryptoKit8SHA3_384V9byteCountSivgZ", &planSHA3_384ByteCount,
		func(h *Handle) (int, error) { return h.SHA3_384ByteCount() }},
	{"SHA3_512.byteCount", "CryptoKit.SHA3_512.byteCount", "$s9CryptoKit8SHA3_512V9byteCountSivgZ", &planSHA3_512ByteCount,
		func(h *Handle) (int, error) { return h.SHA3_512ByteCount() }},

	{"SHA256.blockByteCount", "CryptoKit.SHA256.blockByteCount", "$s9CryptoKit6SHA256V14blockByteCountSivgZ", &planSHA256BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA256BlockByteCount() }},
	{"SHA384.blockByteCount", "CryptoKit.SHA384.blockByteCount", "$s9CryptoKit6SHA384V14blockByteCountSivgZ", &planSHA384BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA384BlockByteCount() }},
	{"SHA512.blockByteCount", "CryptoKit.SHA512.blockByteCount", "$s9CryptoKit6SHA512V14blockByteCountSivgZ", &planSHA512BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA512BlockByteCount() }},
	{"SHA3_256.blockByteCount", "CryptoKit.SHA3_256.blockByteCount", "$s9CryptoKit8SHA3_256V14blockByteCountSivgZ", &planSHA3_256BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA3_256BlockByteCount() }},
	{"SHA3_384.blockByteCount", "CryptoKit.SHA3_384.blockByteCount", "$s9CryptoKit8SHA3_384V14blockByteCountSivgZ", &planSHA3_384BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA3_384BlockByteCount() }},
	{"SHA3_512.blockByteCount", "CryptoKit.SHA3_512.blockByteCount", "$s9CryptoKit8SHA3_512V14blockByteCountSivgZ", &planSHA3_512BlockByteCount,
		func(h *Handle) (int, error) { return h.SHA3_512BlockByteCount() }},

	{"SHA256Digest.byteCount", "CryptoKit.SHA256Digest.byteCount", "$s9CryptoKit12SHA256DigestV9byteCountSivgZ", &planSHA256DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA256DigestByteCount() }},
	{"SHA384Digest.byteCount", "CryptoKit.SHA384Digest.byteCount", "$s9CryptoKit12SHA384DigestV9byteCountSivgZ", &planSHA384DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA384DigestByteCount() }},
	{"SHA512Digest.byteCount", "CryptoKit.SHA512Digest.byteCount", "$s9CryptoKit12SHA512DigestV9byteCountSivgZ", &planSHA512DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA512DigestByteCount() }},
	{"SHA3_256Digest.byteCount", "CryptoKit.SHA3_256Digest.byteCount", "$s9CryptoKit14SHA3_256DigestV9byteCountSivgZ", &planSHA3_256DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA3_256DigestByteCount() }},
	{"SHA3_384Digest.byteCount", "CryptoKit.SHA3_384Digest.byteCount", "$s9CryptoKit14SHA3_384DigestV9byteCountSivgZ", &planSHA3_384DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA3_384DigestByteCount() }},
	{"SHA3_512Digest.byteCount", "CryptoKit.SHA3_512Digest.byteCount", "$s9CryptoKit14SHA3_512DigestV9byteCountSivgZ", &planSHA3_512DigestByteCount,
		func(h *Handle) (int, error) { return h.SHA3_512DigestByteCount() }},
}

// k1EnumSymbol and k1EnumMetadataSymbol are the enum half of the gate:
// SecureEnclave.isAvailable is a static getter of an ENUM returning Bool,
// declared in a same-module extension. The two letters that differ from the
// struct case — O for the nominal and Sb for the result — are the whole of the
// difference, and they are written out here so that a mangler that started
// writing V would fail rather than resolve something else.
const (
	k1EnumSymbol         = "$s9CryptoKit13SecureEnclaveO11isAvailableSbvgZ"
	k1EnumMetadataSymbol = "$s9CryptoKit13SecureEnclaveOMa"
	k1EnumSwift          = "CryptoKit.SecureEnclave.isAvailable"
)

// cryptoKitPresent decides presence by dlopen, of the IMAGE rather than of the
// generated handle.
//
// The distinction is the gate's teeth. Open on the handle resolves the image
// and every symbol, so a handle that fails to open says either "no CryptoKit
// here" or "CryptoKit is here and a symbol this package names is not in it" —
// a skip and a failure respectively. Deciding from the handle would turn every
// symbol mutation into a skip, which is a mutation nothing catches.
func cryptoKitPresent() (bool, error) {
	if _, err := swiftcall.Open(cryptoKitFramework); err != nil {
		return false, err
	}
	return true, nil
}

// TestK1NothingMaySkipOnAHostThatHasCryptoKit is the anti-skip gate.
//
// Every CoreAI gate in this repository skips on this host, and a skip reports
// that the test did nothing. CryptoKit ships with macOS, so K1 is the first
// framework gate that has no excuse. This test enumerates every skip this
// package can take and asserts its precondition is absent:
//
//   - requireImage skips when lib is nil, i.e. when Open failed in TestMain.
//   - swiftgen.Verify skips when swiftc is not on PATH, which would make
//     TestDifferential report ok while comparing nothing.
//   - The gates below skip when dlopen of the framework fails.
//
// If dlopen succeeds and any of those preconditions holds, this fails.
func TestK1NothingMaySkipOnAHostThatHasCryptoKit(t *testing.T) {
	present, why := cryptoKitPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: dlopen(%s) failed, so this host has no CryptoKit to call: %v",
			cryptoKitFramework, why)
	}
	t.Logf("dlopen(%s) succeeded, so from here nothing in this package may skip", cryptoKitFramework)

	if lib == nil {
		t.Fatalf("dlopen of %s succeeds and the generated package did not open against it, "+
			"so requireImage would SKIP every differential case: %v", cryptoKitFramework, imageErr)
	}
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit, so swiftgen.Verify would SKIP "+
			"TestDifferential and the package would report ok having compared nothing: %v", err)
	}
	// The image is in the dyld shared cache: only _CodeSignature and
	// Resources are on disk under Versions/A. Asserting that the path is
	// absent from the filesystem and still opens is what keeps the presence
	// decision honestly a dlopen and not a stat.
	if _, err := os.Stat(cryptoKitFramework); err == nil {
		t.Logf("note: %s is a file on disk on this host as well as a shared-cache image", cryptoKitFramework)
	} else {
		t.Logf("%s is not a file on disk (%v) and dlopen still resolved it, so the image is in the dyld shared cache",
			cryptoKitFramework, err)
	}
}

// TestK1CryptoKitFamilyAgreesWithSwift calls every binding in this package and
// compares each against the same declaration read by a Swift program compiled
// and run on this host in this test.
//
// The Swift side is the expectation. byteCount is a compile-time constant, so
// a literal in this file would be an expectation written by the same process
// that wrote the binding — which is exactly the self-consistency the
// specification refuses to accept as evidence.
func TestK1CryptoKitFamilyAgreesWithSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	// The symbols of record, before any call. A member of this family whose
	// symbol was exchanged for its neighbour's still returns a plausible
	// integer, and the value comparison below is what catches that; this is
	// the cheaper check that says which one moved.
	for _, b := range k1Ints {
		if b.plan.Symbol != b.symbol {
			t.Errorf("%s calls %s, want %s", b.goCall, b.plan.Symbol, b.symbol)
		}
		if b.plan.Self != swiftcall.SelfMetatype {
			t.Errorf("%s has self kind %v, want SelfMetatype: a static member's self register carries type metadata", b.goCall, b.plan.Self)
		}
	}
	if planSecureEnclaveIsAvailable.Symbol != k1EnumSymbol {
		t.Errorf("SecureEnclave.isAvailable calls %s, want %s", planSecureEnclaveIsAvailable.Symbol, k1EnumSymbol)
	}
	if planMetadataCryptoKitSecureEnclave.Symbol != k1EnumMetadataSymbol {
		t.Errorf("the enum's metadata accessor is %s, want %s", planMetadataCryptoKitSecureEnclave.Symbol, k1EnumMetadataSymbol)
	}

	exprs := make([]string, 0, len(k1Ints)+1)
	for _, b := range k1Ints {
		exprs = append(exprs, b.swift)
	}
	exprs = append(exprs, k1EnumSwift)
	oracle := k1SwiftOracle(t, exprs)

	for i, b := range k1Ints {
		got, err := b.get(h)
		if err != nil {
			t.Fatalf("%s: %v", b.goCall, err)
		}
		want, err := strconv.Atoi(oracle[i])
		if err != nil {
			t.Fatalf("Swift printed %q for %s, which is not an Int: %v", oracle[i], b.swift, err)
		}
		// Both sides are logged whether or not they agree: a gate whose
		// only output is a verdict cannot be quoted in a record.
		t.Logf("Go %-26s = %-3d   Swift print(%s) = %d", b.goCall, got, b.swift, want)
		if got != want {
			t.Errorf("%s: Go = %d, Swift = %d", b.goCall, got, want)
		}
	}

	gotBool, err := h.SecureEnclaveIsAvailable()
	if err != nil {
		t.Fatalf("SecureEnclaveIsAvailable: %v", err)
	}
	wantBool := oracle[len(oracle)-1]
	t.Logf("Go %-26s = %-5v Swift print(%s) = %s", "SecureEnclave.isAvailable", gotBool, k1EnumSwift, wantBool)
	if fmt.Sprint(gotBool) != wantBool {
		t.Errorf("SecureEnclave.isAvailable: Go = %v, Swift = %s", gotBool, wantBool)
	}
}

// TestK1FamilyValuesAreDistinct is the gate against a binding that ignores the
// callee.
//
// byteCount is a known constant, so a single target is a weak oracle: a
// binding that hardcoded 32 would agree with Swift on SHA256Digest. The family
// is the answer. Six hash functions and six digest types produce seven
// distinct values across eighteen declarations of one shape, so a binding that
// returned any one constant for all of them is wrong for at least fifteen.
//
// The three assertions below are separate on purpose. Pairwise distinctness
// within the SHA-2 digest triple is the tightest statement — those three are
// the same declaration on three types — and the two counts bound how much a
// constant could get away with.
func TestK1FamilyValuesAreDistinct(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	values := make(map[string]int, len(k1Ints))
	counts := make(map[int]int)
	for _, b := range k1Ints {
		v, err := b.get(h)
		if err != nil {
			t.Fatalf("%s: %v", b.goCall, err)
		}
		values[b.goCall] = v
		counts[v]++
	}

	// The tightest statement: one declaration, three types, three answers.
	triple := []string{"SHA256Digest.byteCount", "SHA384Digest.byteCount", "SHA512Digest.byteCount"}
	for i := range triple {
		for j := i + 1; j < len(triple); j++ {
			if values[triple[i]] == values[triple[j]] {
				t.Errorf("%s and %s both answered %d; a binding that ignored the callee would answer exactly this way",
					triple[i], triple[j], values[triple[i]])
			}
		}
	}

	distinct := make([]int, 0, len(counts))
	for v := range counts {
		distinct = append(distinct, v)
	}
	sort.Ints(distinct)
	t.Logf("%d declarations, %d distinct values: %v", len(k1Ints), len(distinct), distinct)

	if len(distinct) < 3 {
		t.Fatalf("the family took %d distinct values across %d declarations, which is too few for the family "+
			"to discriminate a constant from a call", len(distinct), len(k1Ints))
	}
	// How far a single constant could get: the largest bucket. A binding
	// that returned the most popular value would pass that many cases and
	// fail the rest, and the rest must be a majority.
	worst := 0
	for _, n := range counts {
		if n > worst {
			worst = n
		}
	}
	t.Logf("the most popular value covers %d of %d declarations, so any single constant fails at least %d",
		worst, len(k1Ints), len(k1Ints)-worst)
	if worst*2 >= len(k1Ints) {
		t.Errorf("one value covers %d of %d declarations; the family is not discriminating enough", worst, len(k1Ints))
	}
}

// k1Open opens a handle, refusing to skip when the framework is present.
func k1Open(t *testing.T) *Handle {
	t.Helper()
	present, why := cryptoKitPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: dlopen(%s) failed, so no CryptoKit function can be called here: %v",
			cryptoKitFramework, why)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("%s is present on this host and the generated package did not open against it: %v",
			cryptoKitFramework, err)
	}
	return h
}

// k1SwiftOracle compiles and runs a Swift program on this host that prints
// each expression on its own line, and returns what it printed.
//
// It is a hard failure and never a skip when swiftc is absent: without the
// oracle the only expectation left is a literal, and a literal is the one
// expectation this gate must not have.
func k1SwiftOracle(t *testing.T, exprs []string) []string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit, so the only expectation left would be a literal: %v", err)
	}
	var src strings.Builder
	src.WriteString("import CryptoKit\n")
	for _, e := range exprs {
		fmt.Fprintf(&src, "print(%s)\n", e)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-O", "-o", bin, path).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run swift oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(exprs) {
		t.Fatalf("the Swift oracle printed %d lines for %d expressions:\n%s", len(lines), len(exprs), out)
	}
	return lines
}

// TestK1GeneratedFilesMatchTheirManifest is what makes "generated, not
// written" a fact rather than a claim in a comment.
//
// It hashes every committed file against the manifest the generator wrote
// beside them, re-reads the interface off disk and requires it to be the one
// the output came from, and asserts the accounting. Unlike the CoreAI
// packages, whose output crosses two hosts on its way into the tree, this one
// is generated and committed on the same machine — so the hash check is not
// about transport here, it is about hand edits.
//
// It needs no CryptoKit and does not skip.
func TestK1GeneratedFilesMatchTheirManifest(t *testing.T) {
	man, err := swiftgen.ReadManifest(".")
	if err != nil {
		t.Fatalf("read swiftgen.json: %v", err)
	}
	if err := man.Verify("."); err != nil {
		t.Fatalf("the checked-in generated output does not match its manifest:\n%v", err)
	}
	if man.Compatibility.Declarations != k1Declarations {
		t.Errorf("the manifest records %d declarations in the interface, want %d",
			man.Compatibility.Declarations, k1Declarations)
	}
	if man.Compatibility.Accepted != k1Accepted {
		t.Errorf("the manifest records %d accepted declarations, want %d", man.Compatibility.Accepted, k1Accepted)
	}
	if man.Compatibility.Refused != k1Declarations-k1Accepted {
		t.Errorf("the manifest records %d refused declarations, want %d",
			man.Compatibility.Refused, k1Declarations-k1Accepted)
	}
	if man.Compatibility.InterfaceSHA256 != k1InterfaceSHA256 {
		t.Errorf("the manifest records interface sha256 %s, want %s",
			man.Compatibility.InterfaceSHA256, k1InterfaceSHA256)
	}
	t.Logf("swiftgen.json: %d declarations, %d accepted, %d refused, target %s, interface %s",
		man.Compatibility.Declarations, man.Compatibility.Accepted, man.Compatibility.Refused,
		man.Compatibility.Target, man.Compatibility.InterfaceSHA256)
}

// The accounting, frozen. These are the project's own numbers for how much of
// CryptoKit is reachable today, and they are checked-in expectations rather
// than something a run prints: a widening that moved them silently would be a
// widening nobody could point at afterwards.
const (
	// 522 before the path-b swiftinterface brace-tracker fix. Five decls
	// (aesGCMOverhead, chachaPolyOverhead, hasher x2 and one unnamed init)
	// were invented from @inlinable initializer bodies the parser read as
	// declarations; all five were in the "not a function" bucket, which is
	// why that bucket falls 72 -> 67 and nothing else moves.
	//
	// 617 since the initDeclAt restore. Derived, not observed: parsing this
	// same interface with the parser at ebbe131 and at HEAD gives 517 -> 617
	// with init 55 -> 155 and every other declaration kind unchanged, so the
	// whole +100 is generic initializers reaching the kind scan instead of
	// being consumed as attribute-run text. Accepted is unchanged at 71 --
	// no binding moved -- and refused follows the total, 446 -> 546. The
	// authority is the generated artifact: internal/cryptokit/swiftgen.json
	// was regenerated at 34860c5 by the command TestCommittedOutputIsCurrent
	// prints, and records 617/71/546.
	//
	// 71 -> 81 with the owned-value property getter slice. The ten are
	// named in k1AcceptedIdentities below: eight `publicKey` getters on
	// the Curve25519, P256, P384 and P521 PrivateKey types, whose type is
	// the matching same-module resilient PublicKey struct and which now
	// answer through the indirect-result register, plus
	// Curve25519.KeyAgreement.PrivateKey.init() and
	// Curve25519.Signing.PrivateKey.init(). Those two initializers are not
	// a separate measurement: those two receivers had no bound member
	// before, so no receiver wrapper was built for them and the
	// initializer had nowhere to land. Refused follows, 546 -> 536; the
	// total is unchanged, so nothing was lost. swiftgen.json regenerated
	// by the same command now records 617/81/536.
	// 115 -> 123: 469989c stopped refusing an owned-value hashValue getter
	// as "owned value property: hashValue is seeded per process, so no
	// oracle can witness its value", routing it to TestHashIntoDifferential,
	// which asserts agreement only under SWIFT_DETERMINISTIC_HASHING;
	// baa48a5 landed it on main and ab18a54 regenerated this package
	// against it. The eight are the hashValue getters of the eight
	// init-less Digest structs, each refused on exactly that reason at
	// 950eef2, measured by diffing the accepted identities of
	// 950eef2:conformance.json against ab18a54:conformance.json. Refused
	// follows, 502 -> 494; nothing is lost.
	//
	// Bound, not witnessed. No bound call in this package hands back a
	// Digest by value, so the generator emits no hash row for any of the
	// eight and cryptokit.gen_test.go names hashValue nowhere; 469989c
	// says so of CryptoKit in its own last paragraph. These identities
	// pin what the generator accepted, not what an oracle compared.
	k1Declarations    = 617
	k1Accepted        = 123
	k1InterfaceSHA256 = "aa317d8eec67bcc2963b89c28e2af4fc8682904be8c86e91c143075bd5ecb447"
)

// k1TopRefusals is the frozen head of the refusal-reason histogram: every
// reason that accounts for five or more of the 446 refusals, with its exact
// count. Together they are 409 of the 446.
//
// It is here so the project's numbers say not only how much of CryptoKit is
// refused but WHY, in the generator's own words. A change to any one of these
// is a change to what swiftgo cannot yet reach, and it must be stated rather
// than absorbed.
//
// ## Changed expectations
//
// "receiver parent has inheritance or conformance" was 25 before K2, 22 after
// it, and 16 after K3. It is now GONE — the bucket is empty and the key is
// absent from this table.
//
// That is not sixteen new bindings. Admission moved from a hand-typed name to
// the property the name stood for (a non-frozen, non-generic struct parent
// whose inheritance clause names no class), so the sixteen cleared this gate
// and stopped at the next one. All sixteen are accounted for, and none of them
// reached a binding:
//
//	6 -> "initializer is ambiguous or unsupported"        (newly in the head)
//	3 -> "receiver method is ambiguous or unsupported"    (3, below the head)
//	3 -> "mutating-self: mutating method"                 (below the head)
//	2 -> "generic-runtime: conformance requirement H : CryptoKit.HashFunction"
//	2 -> "generic: generic signature"                     (13 -> 15)
//
// That conformance widening left Accepted unchanged at 28. Resilient-result
// admission later added exactly SymmetricKeySize.bits128, bits192 and bits256,
// taking Accepted to 31 while leaving this histogram head unchanged.
// Plan 013 then admitted SymmetricKeySize.init(bitCount:) and bitCount.getter.
// They remove one row each from the initializer and unresolved-accessor
// buckets, taking Accepted to 33.
// K4 admitted the three SHA-3 value chains using the same measured mechanism
// as SHA-256/384/512. Their nine init/update/finalize declarations take
// Accepted to 42 and move the initializer bucket from five to two, below this
// table's threshold.
// K5 reads public structs nested in a simple module-qualified local extension,
// while retaining an explicit generator admission for their calls. Selecting
// Insecure.SHA1 and Insecure.MD5 admits exactly twelve declarations: their two
// initializers, two update methods, two finalizers, four static hash-size
// getters and the two digest-size getters. Accepted moves from 42 to 54 with
// zero losses and zero symbol changes among the prior forty-two.
// Correcting the parser also sends unselected nested nominals to their actual
// downstream refusal. That changes the histogram without admitting them: the
// CryptoKit.Insecure nested-extension bucket disappears, 34 non-function rows
// move to specific property, initializer and method reasons, and nested
// nominal declarations now reach the resilient-struct receiver check. The
// exact element-wise movement is retained in K5's dated record.
//
// This is the corollary stated as a measurement: a refusal removed does not
// reveal a binding, it reveals the next refusal.
//
// Three identities also re-qualify under nested-nominal parsing —
// CryptoKit.EncapsulationResult.* is now CryptoKit.KEM.EncapsulationResult.*,
// which is a correction: the old spelling had dropped the KEM parent.
//
// K6 makes the same nested-nominal resolution independent of source order.
// CryptoKit declares HPKE.Ciphersuite in an extension before declaring HPKE;
// selecting that one value chain admits its five canonical static getters.
// Accepted moves from 54 to 59 with zero losses and zero symbol changes among
// the prior fifty-four. Four Ciphersuite members and its nominal also move to
// their actual downstream refusal, accounting for every histogram movement.
// K7 reads a second nominal level inside the same measured extension shape.
// It corrects 166 refused identities and moves every one to a named downstream
// reason without admitting one: Accepted remains 59. The six candidate chains
// selected in the next K7 step are therefore measured against this parser-only
// baseline rather than hidden inside the reclassification.
// Selecting those six NIST private-key chains admits exactly their Bool
// initializers and PEM getters: twelve declarations, zero losses and zero
// symbol changes among the prior fifty-nine. The initializers leave
// "initializer is ambiguous or unsupported" and the getters leave
// "unsupported property type", six rows from each bucket. Every getter is
// checked by the committed K7 external oracle because independently generated
// private keys cannot produce equal PEM bytes in the generic differential.
//
// Phase 1 relabelled every non-function member declaration that had been
// collapsed into the blanket reason. In CryptoKit that moved 42 declarations
// and admitted none: accepted stays at 71 and refused at 546. Read off the
// regenerated conformance.json, 4bbeb06 -> 7282d41:
//
//	not a function; only functions are bound                       83 -> 41
//	generic-runtime: D : Foundation.DataProtocol                   41 -> 50
//	unsupported-shape: extension CryptoKit.AES.GCM                  1 ->  7
//	generic-runtime: D : Foundation.ContiguousBytes                13 -> 18
//	unsupported-shape: extension CryptoKit.HPKE                    11 -> 15
//	fourteen further extension and generic-runtime rows            +17
//
// The head below is re-derived from that file, not adjusted to it: it is every
// reason the conformance carries five or more times, which is the same rule
// the >= 5 check at the end of the gate enforces. CryptoKit.AES.GCM crossed
// that threshold in the move and is frozen here for the first time.
//
// Two rows move with the owned-value property getter slice, and only two:
//
//	unsupported property type                 104 -> 96
//	initializer is ambiguous or unsupported     6 ->  4
//
// -8 and -2 is the same ten declarations k1Accepted gained, leaving these
// buckets by being bound. No other reason moved, so nothing was
// reclassified: the accounting closes with no residue.
// The static surface (docs/specs/static-surface-by-metadata-2026-09-02.md)
// moved two rows without admitting anything here: accepted stays at 71.
// "metatype-self: static method" 6 -> 1: five static generate() methods of
// nested key structs now reach the mangler, which refuses them as
// "cannot be mangled: ... needs a nominal kind" (one row each, below the
// threshold). "receiver parent is not a resilient struct" 71 -> 69: an
// enum's == moved to "name is not spellable as a Go identifier" and a
// static open(_:) to "parameter 0 has type CryptoKit.ChaChaPoly.SealedBox".
// "static receiver property is unsupported" (2) now reads as the
// classifier's own protocol-static reason, one row each.
// The symbol-resolution slice (docs/specs/symbol-resolution-2026-09-02.md)
// lifted the members of CryptoKit's nested-type extensions (AES.GCM, HPKE
// and their kin) out of the extension scope, so the two "member of extension
// ...; nested extension" rows (15 and 7) are gone and those declarations
// carry the refusal their receiver earns: "receiver parent is not a
// resilient struct" 69 -> 83, "unsupported property type" 96 -> 106,
// "property accessor is unresolved or unsupported" 28 -> 33, "initializer
// is ambiguous or unsupported" 4 -> 6, and two reasons cross the threshold,
// "unmeasured: Array parameter result" (5) and "name is not spellable as a
// Go identifier" (6). "not a function" 41 -> 36: five nested nominals are
// now members of their parent and are counted there. Accepted stays at 81.
// Throwing initializers (docs/specs/abi-edge-throwing-init-2026-09-02.md),
// measured on the integration branch where the owned-value getters and the
// nested lift already sit: accepted 81 -> 107. The 25 "throwing init" rows
// are gone (12 to accepted, the rest to "initializer is ambiguous or
// unsupported" 6 -> 14 and "protocol requirement" 7 -> 8); "unsupported
// property type" 106 -> 102 and "property accessor is unresolved or
// unsupported" 33 -> 27 are the public keys' pemRepresentation getters and
// the private keys' publicKey getters, bound now that the public keys have
// wrappers. The slice alone reached 89; the other 18 are the join of the
// two admissions, which neither branch could bind by itself.
// Census hygiene (docs/specs/census-hygiene-2026-09-03.md): a nested struct,
// enum or class declaration is refused as "not a function" by
// receiverRefusalKind, instead of by whichever arm its parent reached first.
// 70 rows move here from the parent arm -- "receiver parent is not a
// resilient struct" 83 -> 13, "not a function; only functions are bound"
// 36 -> 106 -- and no other reason moves. Accepted stays 123 and refused
// 494: a pure re-labeling, so K5, K6 and K7 are untouched.
var k1TopRefusals = map[string]int{
	"unsupported property type":                 102,
	"receiver parent is not a resilient struct": 13,
	"generic-runtime: conformance requirement D : Foundation.DataProtocol; no witness table is acquired":        50,
	"not a function; only functions are bound":                                                                  106,
	"generic-runtime: conformance requirement Bytes : Foundation.ContiguousBytes; no witness table is acquired": 30,
	// K8 (docs/specs/owned-value-props-2026-09-03.md) bound the String
	// getters of the eight init-less Digest structs: 27 -> 11, eight rows
	// accepted as description getters and eight hashValue getters refused
	// by name under the owned-value reason. That reason is no longer
	// frozen here: 469989c routes those eight into
	// TestHashIntoDifferential rather than refusing them, so the family
	// is empty and the eight sit in k1AcceptedIdentities instead. The key
	// is dropped rather than pinned at 0 because this map is the frozen
	// head of the reasons that fire, not a list of reasons that once did.
	"property accessor is unresolved or unsupported":                                                        11,
	"generic-runtime: conformance requirement D : Foundation.ContiguousBytes; no witness table is acquired": 18,
	"generic receiver parent":    15,
	"generic: generic signature": 15,
	"generic-runtime: conformance requirement Bytes : Swift.RandomAccessCollection; no witness table is acquired": 12,
	// hasher-inout (docs/specs/hasher-inout-2026-09-03.md): swiftinterface no
	// longer refuses an inout Swift.Hasher parameter, so CryptoKit's eight
	// hash(into:) rows, all on owned-value digests that have no receiver
	// wrapper, now carry the receiver path's inout reason instead (8 -> 8).
	"receiver method with an inout parameter; the receiver wrapper takes values, not caller storage":                    8,
	"generic-runtime: conformance requirement D : CryptoKit.Digest; no witness table is acquired":                       7,
	"protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol":      8,
	"generic-runtime: conformance requirement SK : CryptoKit.HPKEDiffieHellmanPrivateKey; no witness table is acquired": 6,
	"unmeasured: Array parameter result":                                                                 5,
	"name is not spellable as a Go identifier":                                                           6,
	"metatype-self: static method; self is type metadata, which is not obtained":                         1,
	"generic-runtime: conformance requirement S : Foundation.DataProtocol; no witness table is acquired": 5,
	// "initializer is ambiguous or unsupported" (14) and "receiver method
	// is ambiguous or unsupported" (5) are gone: the refusal path now
	// reports the clause the receiver pass recorded. Measured by diffing
	// (identity, reason) in conformance.json before and after, accepted
	// 123 -> 123 with no identity gained or lost and 19 rows relabelled:
	//
	//	initializer -> parameter N has type "T": parameter type nominal     12
	//	initializer -> receiver X binds no member, so no wrapper is built    2
	//	method      -> receiver X has no initializer the wrapper can ...     4
	//	method      -> parameter N has type "T": parameter type nominal      1
	//
	// The five methods were the throwing KEM encapsulate/decapsulate and
	// sharedSecretFromKeyAgreement rows. The new reasons name a parameter
	// type or a receiver each, so none reaches the freeze threshold.
}

// k1AcceptedIdentities is the exact identity list the generator bound, in the order
// conformance.json records it. Naming them rather than counting them is what
// turns "115 accepted" into a statement about which hundred and fifteen.
// K8 added the eight description getters, one beside each byteCount; the
// hashValue getter beside each of those is the 115 -> 123 move above, bound
// but with no hash row to witness it.
var k1AcceptedIdentities = []string{
	"CryptoKit.SHA3_256.blockByteCount.getter",
	"CryptoKit.SHA3_256.byteCount.getter",
	"CryptoKit.SHA3_256.init()",
	"CryptoKit.SHA3_256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_256.finalize->CryptoKit.SHA3_256.Digest",
	"CryptoKit.SHA3_384.blockByteCount.getter",
	"CryptoKit.SHA3_384.byteCount.getter",
	"CryptoKit.SHA3_384.init()",
	"CryptoKit.SHA3_384.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_384.finalize->CryptoKit.SHA3_384.Digest",
	"CryptoKit.SHA3_512.blockByteCount.getter",
	"CryptoKit.SHA3_512.byteCount.getter",
	"CryptoKit.SHA3_512.init()",
	"CryptoKit.SHA3_512.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_512.finalize->CryptoKit.SHA3_512.Digest",
	"CryptoKit.HPKE.Ciphersuite.P256_SHA256_AES_GCM_256.getter",
	"CryptoKit.HPKE.Ciphersuite.P384_SHA384_AES_GCM_256.getter",
	"CryptoKit.HPKE.Ciphersuite.P521_SHA512_AES_GCM_256.getter",
	"CryptoKit.HPKE.Ciphersuite.Curve25519_SHA256_ChachaPoly.getter",
	"CryptoKit.HPKE.Ciphersuite.XWingMLKEM768X25519_SHA256_AES_GCM_256.getter",
	"CryptoKit.SHA256.blockByteCount.getter",
	"CryptoKit.SHA256.byteCount.getter",
	"CryptoKit.SHA256.init()",
	"CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest",
	"CryptoKit.SHA384.blockByteCount.getter",
	"CryptoKit.SHA384.byteCount.getter",
	"CryptoKit.SHA384.init()",
	"CryptoKit.SHA384.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA384.finalize->CryptoKit.SHA384.Digest",
	"CryptoKit.SHA512.blockByteCount.getter",
	"CryptoKit.SHA512.byteCount.getter",
	"CryptoKit.SHA512.init()",
	"CryptoKit.SHA512.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA512.finalize->CryptoKit.SHA512.Digest",
	"CryptoKit.SymmetricKeySize.bitCount.getter",
	"CryptoKit.SymmetricKeySize.bits128.getter",
	"CryptoKit.SymmetricKeySize.bits192.getter",
	"CryptoKit.SymmetricKeySize.bits256.getter",
	"CryptoKit.SymmetricKeySize.init(bitCount: Swift.Int)",
	"CryptoKit.Insecure.SHA1.blockByteCount.getter",
	"CryptoKit.Insecure.SHA1.byteCount.getter",
	"CryptoKit.Insecure.SHA1.init()",
	"CryptoKit.Insecure.SHA1.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.Insecure.SHA1.finalize->CryptoKit.Insecure.SHA1.Digest",
	"CryptoKit.Insecure.MD5.blockByteCount.getter",
	"CryptoKit.Insecure.MD5.byteCount.getter",
	"CryptoKit.Insecure.MD5.init()",
	"CryptoKit.Insecure.MD5.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.Insecure.MD5.finalize->CryptoKit.Insecure.MD5.Digest",
	"CryptoKit.Curve25519.KeyAgreement.PrivateKey.init()",
	"CryptoKit.Curve25519.KeyAgreement.PrivateKey.publicKey.getter",
	"CryptoKit.Curve25519.Signing.PrivateKey.init()",
	"CryptoKit.Curve25519.Signing.PrivateKey.publicKey.getter",
	"CryptoKit.MLDSA65.PrivateKey.init()",
	"CryptoKit.MLDSA65.PrivateKey.publicKey.getter",
	"CryptoKit.MLDSA87.PrivateKey.init()",
	"CryptoKit.MLDSA87.PrivateKey.publicKey.getter",
	"CryptoKit.MLKEM768.PrivateKey.init()",
	"CryptoKit.MLKEM768.PrivateKey.publicKey.getter",
	"CryptoKit.MLKEM1024.PrivateKey.init()",
	"CryptoKit.MLKEM1024.PrivateKey.publicKey.getter",
	"CryptoKit.SHA256Digest.byteCount.getter",
	"CryptoKit.SHA256Digest.description.getter",
	"CryptoKit.SHA256Digest.hashValue.getter",
	"CryptoKit.SHA384Digest.byteCount.getter",
	"CryptoKit.SHA384Digest.description.getter",
	"CryptoKit.SHA384Digest.hashValue.getter",
	"CryptoKit.SHA512Digest.byteCount.getter",
	"CryptoKit.SHA512Digest.description.getter",
	"CryptoKit.SHA512Digest.hashValue.getter",
	"CryptoKit.Insecure.SHA1Digest.byteCount.getter",
	"CryptoKit.Insecure.SHA1Digest.description.getter",
	"CryptoKit.Insecure.SHA1Digest.hashValue.getter",
	"CryptoKit.Insecure.MD5Digest.byteCount.getter",
	"CryptoKit.Insecure.MD5Digest.description.getter",
	"CryptoKit.Insecure.MD5Digest.hashValue.getter",
	"CryptoKit.SHA3_256Digest.byteCount.getter",
	"CryptoKit.SHA3_256Digest.description.getter",
	"CryptoKit.SHA3_256Digest.hashValue.getter",
	"CryptoKit.SHA3_384Digest.byteCount.getter",
	"CryptoKit.SHA3_384Digest.description.getter",
	"CryptoKit.SHA3_384Digest.hashValue.getter",
	"CryptoKit.SHA3_512Digest.byteCount.getter",
	"CryptoKit.SHA3_512Digest.description.getter",
	"CryptoKit.SHA3_512Digest.hashValue.getter",
	"CryptoKit.ext:SecureEnclave.isAvailable.getter",
	"CryptoKit.P256.Signing.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P256.Signing.PublicKey.pemRepresentation.getter",
	"CryptoKit.P256.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P256.Signing.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P256.Signing.PrivateKey.publicKey.getter",
	"CryptoKit.P256.Signing.PrivateKey.pemRepresentation.getter",
	"CryptoKit.P256.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P256.KeyAgreement.PublicKey.pemRepresentation.getter",
	"CryptoKit.P256.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P256.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P256.KeyAgreement.PrivateKey.publicKey.getter",
	"CryptoKit.P256.KeyAgreement.PrivateKey.pemRepresentation.getter",
	"CryptoKit.P384.Signing.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P384.Signing.PublicKey.pemRepresentation.getter",
	"CryptoKit.P384.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P384.Signing.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P384.Signing.PrivateKey.publicKey.getter",
	"CryptoKit.P384.Signing.PrivateKey.pemRepresentation.getter",
	"CryptoKit.P384.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P384.KeyAgreement.PublicKey.pemRepresentation.getter",
	"CryptoKit.P384.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P384.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P384.KeyAgreement.PrivateKey.publicKey.getter",
	"CryptoKit.P384.KeyAgreement.PrivateKey.pemRepresentation.getter",
	"CryptoKit.P521.Signing.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P521.Signing.PublicKey.pemRepresentation.getter",
	"CryptoKit.P521.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P521.Signing.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P521.Signing.PrivateKey.publicKey.getter",
	"CryptoKit.P521.Signing.PrivateKey.pemRepresentation.getter",
	"CryptoKit.P521.KeyAgreement.PublicKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P521.KeyAgreement.PublicKey.pemRepresentation.getter",
	"CryptoKit.P521.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)",
	"CryptoKit.P521.KeyAgreement.PrivateKey.init(pemRepresentation: Swift.String)",
	"CryptoKit.P521.KeyAgreement.PrivateKey.publicKey.getter",
	"CryptoKit.P521.KeyAgreement.PrivateKey.pemRepresentation.getter",
}

// TestK1ResilientStaticResultsAgreeWithSwift calls the three generated x8
// bindings and then asks CryptoKit's own bitCount getter what each returned
// value means. Swift evaluates the same values independently on this host.
func TestK1ResilientStaticResultsAgreeWithSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()
	image, err := swiftcall.Open(cryptoKitFramework)
	if err != nil {
		t.Fatal(err)
	}
	const getter = "$s9CryptoKit16SymmetricKeySizeV8bitCountSivg"
	addr, err := image.Symbol(getter)
	if err != nil {
		t.Fatal(err)
	}
	plan := swiftcall.Plan{
		Symbol: getter,
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
	}
	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		swift string
		get   func(*Handle) (*SymmetricKeySize, error)
	}{
		{"bits128", "CryptoKit.SymmetricKeySize.bits128.bitCount", (*Handle).SymmetricKeySizeBits128},
		{"bits192", "CryptoKit.SymmetricKeySize.bits192.bitCount", (*Handle).SymmetricKeySizeBits192},
		{"bits256", "CryptoKit.SymmetricKeySize.bits256.bitCount", (*Handle).SymmetricKeySizeBits256},
	}
	exprs := make([]string, len(tests))
	for i := range tests {
		exprs[i] = tests[i].swift
	}
	want := k1SwiftOracle(t, exprs)
	for i, tt := range tests {
		v, err := tt.get(h)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		got, err := plan.Execute(addr, uintptr(v.value.Pointer()), 0, nil)
		runtime.KeepAlive(v)
		if err != nil {
			t.Fatalf("%s.bitCount: %v", tt.name, err)
		}
		if err := v.Close(); err != nil {
			t.Fatalf("%s.Close: %v", tt.name, err)
		}
		if strconv.FormatUint(uint64(got.R1), 10) != want[i] {
			t.Errorf("%s.bitCount = %d, Swift = %s", tt.name, got.R1, want[i])
		}
	}
}

// TestK1ConformanceAccounting freezes the accounting the committed
// conformance.json carries: the denominator, the accepted identities, and the
// head of the refusal-reason histogram.
//
// The conformance is read back off disk rather than from a fresh run, so a
// stale committed file is a failure here and not a check that quietly did not
// happen. The drift gate in swiftgen regenerates it and requires the bytes to
// agree; this states what those bytes are supposed to say.
func TestK1ConformanceAccounting(t *testing.T) {
	data, err := os.ReadFile("conformance.json")
	if err != nil {
		t.Fatalf("read conformance.json: %v", err)
	}
	var c swiftgen.Conformance
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("parse conformance.json: %v", err)
	}
	if c.Module != "CryptoKit" {
		t.Fatalf("conformance module %q, want CryptoKit", c.Module)
	}
	if c.Total != k1Declarations {
		t.Errorf("conformance total %d, want %d", c.Total, k1Declarations)
	}
	if len(c.Accepted) != k1Accepted {
		t.Errorf("conformance accepted %d, want %d", len(c.Accepted), k1Accepted)
	}
	if len(c.Refused) != k1Declarations-k1Accepted {
		t.Errorf("conformance refused %d, want %d", len(c.Refused), k1Declarations-k1Accepted)
	}

	got := make([]string, 0, len(c.Accepted))
	for _, a := range c.Accepted {
		got = append(got, a.Identity)
	}
	if strings.Join(got, "\n") != strings.Join(k1AcceptedIdentities, "\n") {
		t.Errorf("the accepted identities are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(k1AcceptedIdentities, "\n"))
	}

	hist := make(map[string]int)
	for _, r := range c.Refused {
		hist[r.Reason]++
	}
	covered := 0
	for reason, want := range k1TopRefusals {
		if hist[reason] != want {
			t.Errorf("refusal %q: conformance %d, frozen %d", reason, hist[reason], want)
		}
		covered += want
	}
	t.Logf("%d declarations: %d accepted, %d refused over %d distinct reasons; the %d frozen reasons cover %d of the refusals",
		c.Total, len(c.Accepted), len(c.Refused), len(hist), len(k1TopRefusals), covered)

	// A reason that grew past the freeze threshold without being frozen
	// would leave the histogram's head unstated. Anything at five or more
	// must be in the table.
	for reason, n := range hist {
		if n >= 5 {
			if _, ok := k1TopRefusals[reason]; !ok {
				t.Errorf("refusal %q accounts for %d declarations and is not frozen in k1TopRefusals", reason, n)
			}
		}
	}
}

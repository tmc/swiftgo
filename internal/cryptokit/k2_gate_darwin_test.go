//go:build darwin

// The K2 gate: CryptoKit COMPUTING, from Go, over bytes Go supplied.
//
// Every swiftgo call before this one READ a value the framework already held —
// deviceArchitectureName, AIModelCache.default, byteCount. K1's own gate says
// so in as many words, and it is why K1 needed a family of nineteen
// declarations to tell a call from a constant: one compile-time constant
// compared against Swift is a comparison two wrong implementations can pass.
//
// This gate has an oracle that is outside that loop. SHA-256 has published
// vectors, and a published constant was not written by the process that wrote
// the binding. So every case below is checked THREE ways in one test:
//
//   - against the published NIST vector, where one exists;
//   - against a Swift program compiled and run on this host, in this test,
//     which reaches the digest's bytes through withUnsafeBytes — the
//     interface-sanctioned route, and therefore an independent check on the
//     raw storage read the Go side makes;
//   - against Go's own crypto/sha256, which is a third implementation and the
//     only one that covers the multi-megabyte case at every split.
//
// Nothing here may skip on a host that has CryptoKit. That is K1's rule and
// [TestK2NothingMaySkipOnAHostThatHasCryptoKit] keeps it true for what K2
// adds.
package cryptokit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// The published vectors. They are written here as constants ON PURPOSE, which
// is the opposite of K1's rule and for the opposite reason: K1's expectation
// had to be Swift's own answer because byteCount is a constant the binding
// could have hardcoded, whereas here the constant is the one thing in the room
// that neither swiftgo nor Swift produced.
//
//   - FIPS 180-4, SHA-256 of the empty message.
//   - FIPS 180-4, SHA-256 of "abc".
//   - FIPS 180-4, the two-block message.
const (
	nistEmpty    = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	nistABC      = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	nistTwoBlock = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"
)

// k2PatternBytes is the multi-megabyte input, produced by a rule rather than
// carried as a literal so that the Swift oracle can build the same bytes
// without a four-megabyte source file.
//
// The rule is a plain linear congruential generator, and it is implemented
// twice on purpose: here, and again in the Swift oracle below. If the two
// implementations ever disagree the Go digest and the Swift digest disagree
// and this gate goes red, which is the outcome a shared rule has to have —
// what it must not do is agree by construction.
func k2PatternBytes(n int) []byte {
	out := make([]byte, n)
	x := uint32(0x9e3779b9)
	for i := range out {
		x = x*1664525 + 1013904223
		out[i] = byte(x >> 24)
	}
	return out
}

// k2PatternSwift is the same generator, in Swift. &* and &+ are the wrapping
// operators; Swift traps on overflow where Go wraps, so the ordinary ones
// would abort rather than produce the same bytes.
const k2PatternSwift = `
func pattern(_ n: Int) -> [UInt8] {
	var out = [UInt8]()
	out.reserveCapacity(n)
	var x: UInt32 = 0x9e3779b9
	for _ in 0..<n {
		x = x &* 1664525 &+ 1013904223
		out.append(UInt8(truncatingIfNeeded: x >> 24))
	}
	return out
}
`

// k2Case is one message, split into the chunks Go feeds to update.
type k2Case struct {
	// name is the case's name, and says how many updates it makes.
	name string
	// chunks are the byte slices handed to Update, in order. Their
	// concatenation is the message.
	chunks [][]byte
	// nist is the published vector, empty when the message is not one of
	// the three published ones.
	nist string
	// swift is the Swift expression for the same chunks, an array of
	// [UInt8].
	swift string
}

// k2Cases builds the case list. The multi-megabyte case is built here rather
// than declared, because its chunk boundaries have to be uneven: a message
// split on block boundaries would never exercise the buffering inside the
// hasher, and the whole point of an incremental route is that a call sees what
// the previous one left.
func k2Cases(t *testing.T) []k2Case {
	t.Helper()
	cases := []k2Case{
		{
			name:   "the empty message, with no update at all",
			chunks: nil,
			nist:   nistEmpty,
			swift:  "[]",
		},
		{
			name:   "the empty message, as one zero-length update",
			chunks: [][]byte{{}},
			nist:   nistEmpty,
			swift:  "[[]]",
		},
		{
			name:   `"abc", as one update`,
			chunks: [][]byte{[]byte("abc")},
			nist:   nistABC,
			swift:  `[Array("abc".utf8)]`,
		},
		{
			name:   `"abc", as three updates`,
			chunks: [][]byte{[]byte("a"), []byte("b"), []byte("c")},
			nist:   nistABC,
			swift:  `[Array("a".utf8), Array("b".utf8), Array("c".utf8)]`,
		},
		{
			name:   `"abc", as two uneven updates`,
			chunks: [][]byte{[]byte("a"), []byte("bc")},
			nist:   nistABC,
			swift:  `[Array("a".utf8), Array("bc".utf8)]`,
		},
		{
			name:   "the FIPS 180-4 two-block message, as one update",
			chunks: [][]byte{[]byte(k2TwoBlockMessage)},
			nist:   nistTwoBlock,
			swift:  `[Array(` + fmt.Sprintf("%q", k2TwoBlockMessage) + `.utf8)]`,
		},
		{
			name:   "the FIPS 180-4 two-block message, split across the block boundary",
			chunks: [][]byte{[]byte(k2TwoBlockMessage[:31]), []byte(k2TwoBlockMessage[31:])},
			nist:   nistTwoBlock,
			swift: `[Array(` + fmt.Sprintf("%q", k2TwoBlockMessage[:31]) + `.utf8), Array(` +
				fmt.Sprintf("%q", k2TwoBlockMessage[31:]) + `.utf8)]`,
		},
	}

	// The multi-megabyte case. 4 MiB in 37 uneven chunks, none of them a
	// multiple of the 64-byte block, so the hasher carries a partial block
	// across almost every call.
	big := k2PatternBytes(k2BigSize)
	var chunks [][]byte
	var swift []string
	off, step := 0, 1
	for off < len(big) {
		n := 4093*step + 7
		if off+n > len(big) {
			n = len(big) - off
		}
		chunks = append(chunks, big[off:off+n])
		swift = append(swift, fmt.Sprintf("Array(big[%d..<%d])", off, off+n))
		off += n
		step++
	}
	if len(chunks) < 10 {
		t.Fatalf("the multi-megabyte case makes %d updates, which is not several", len(chunks))
	}
	cases = append(cases, k2Case{
		name:   fmt.Sprintf("%d bytes of pattern, as %d uneven updates", len(big), len(chunks)),
		chunks: chunks,
		swift:  "[" + strings.Join(swift, ", ") + "]",
	})
	return cases
}

// k2TwoBlockMessage is FIPS 180-4's second SHA-256 example: 56 bytes, which is
// one byte past the point where the length padding no longer fits in the first
// block, so hashing it takes two compression rounds.
const k2TwoBlockMessage = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"

// k2BigSize is four mebibytes.
const k2BigSize = 4 << 20

// TestK2SHA256FromGoAgreesWithNISTAndWithSwift is the gate.
//
// Every digest below is computed by the GENERATED binding: Go allocates the
// hasher's storage, hands CryptoKit the address of it and the bounds of Go's
// own bytes, and reads the answer out of storage Go allocated for it. The
// three expectations are independent of each other and two of them are
// independent of swiftgo.
func TestK2SHA256FromGoAgreesWithNISTAndWithSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	cases := k2Cases(t)
	oracle := k2SwiftOracle(t, cases)

	for i, c := range cases {
		got := k2Digest(t, h, c.chunks)
		message := bytes.Join(c.chunks, nil)
		want := sha256.Sum256(message)
		goSum := hex.EncodeToString(want[:])

		t.Logf("%-60s Go+CryptoKit %s", c.name, got)
		if c.nist != "" {
			t.Logf("%-60s NIST         %s", "", c.nist)
			if got != c.nist {
				t.Errorf("%s: Go+CryptoKit = %s, published NIST vector = %s", c.name, got, c.nist)
			}
		}
		if got != oracle[i] {
			t.Errorf("%s: Go+CryptoKit = %s, Swift on this host = %s", c.name, got, oracle[i])
		}
		if got != goSum {
			t.Errorf("%s: Go+CryptoKit = %s, Go crypto/sha256 = %s", c.name, got, goSum)
		}
	}
}

// TestK2TheSecondUpdateSeesTheFirst is the assertion that the route is
// incremental rather than one call that happens to be right.
//
// Splitting a message across two calls and getting the one-call answer is the
// only observation that says the second call saw what the first left. It is
// asserted here on its own, over messages of every size class around the
// 64-byte block, and at every split of each, rather than being left implicit
// in the case list above.
func TestK2TheSecondUpdateSeesTheFirst(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	for _, n := range []int{0, 1, 55, 56, 63, 64, 65, 127, 128, 1000} {
		message := k2PatternBytes(n)
		whole := k2Digest(t, h, [][]byte{message})
		for split := 0; split <= n; split++ {
			two := k2Digest(t, h, [][]byte{message[:split], message[split:]})
			if two != whole {
				t.Fatalf("%d bytes split at %d: two updates = %s, one update = %s", n, split, two, whole)
			}
		}
		t.Logf("%4d bytes: all %d splits into two updates equal the one-update digest %s", n, n+1, whole)
	}
}

// TestK2DigestStorageIsTheSizeTheFrameworkReports is the run-time assertion
// under StorageBytes, and it exists because the generated binding makes no
// claim about what the digest's bytes MEAN.
//
// Two facts are checked against the framework's own answers rather than
// against a constant in this file: the value witness table calls the value
// trivial, so copying its storage is sound; and its size is the byteCount
// SHA256Digest itself reports, which K1 already binds. The second is the one
// that would have caught the counterexample inside this very framework —
// Insecure.SHA1Digest is 24 bytes of storage for a 20-byte digest, so "the
// struct's size is its byte count" is FALSE for a sibling type and must be
// asserted rather than assumed here.
func TestK2DigestStorageIsTheSizeTheFrameworkReports(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	byteCount, err := h.SHA256DigestByteCount()
	if err != nil {
		t.Fatalf("SHA256DigestByteCount: %v", err)
	}
	s, err := h.NewSHA256()
	if err != nil {
		t.Fatalf("NewSHA256: %v", err)
	}
	defer s.Close()
	d, err := s.Finalize()
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	defer d.Close()

	size, err := d.Size()
	if err != nil {
		t.Fatalf("Size: %v", err)
	}
	raw, err := d.StorageBytes()
	if err != nil {
		t.Fatalf("StorageBytes: %v", err)
	}
	t.Logf("SHA256Digest: value witness size %d, CryptoKit.SHA256Digest.byteCount %d, StorageBytes %d",
		size, byteCount, len(raw))
	if size != byteCount {
		t.Errorf("the value witness table reports size %d and the framework reports byteCount %d; "+
			"the storage read is only the digest while those agree, and Insecure.SHA1Digest is a "+
			"type in this same framework where they do not", size, byteCount)
	}
	if len(raw) != size {
		t.Errorf("StorageBytes returned %d bytes for a value of size %d", len(raw), size)
	}
}

// TestK2FinalizeDoesNotConsumeTheReceiver holds the two facts a caller of an
// incremental hasher needs and that nothing in the interface states.
//
// finalize is not declared consuming and not declared mutating, but "reads the
// state" and "ends it" are both consistent with that, and they differ for a
// caller. Measured here rather than assumed: a second finalize on the same
// receiver answers the same digest, and an update after a finalize continues
// the same accumulation rather than starting over.
func TestK2FinalizeDoesNotConsumeTheReceiver(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	s, err := h.NewSHA256()
	if err != nil {
		t.Fatalf("NewSHA256: %v", err)
	}
	defer s.Close()
	if err := s.Update([]byte("a")); err != nil {
		t.Fatalf("Update: %v", err)
	}
	first := k2Finalize(t, s)
	second := k2Finalize(t, s)
	if first != second {
		t.Errorf("two finalizes on one receiver answered %s and %s", first, second)
	}
	wantA := sha256.Sum256([]byte("a"))
	if first != hex.EncodeToString(wantA[:]) {
		t.Errorf(`finalize after update("a") = %s, want %s`, first, hex.EncodeToString(wantA[:]))
	}
	if err := s.Update([]byte("bc")); err != nil {
		t.Fatalf("Update: %v", err)
	}
	third := k2Finalize(t, s)
	if third != nistABC {
		t.Errorf(`update("a"), two finalizes, update("bc"), finalize = %s, want SHA256("abc") = %s`, third, nistABC)
	}
	t.Logf("finalize twice = %s = %s; update after finalize continues, and reaches %s", first, second, third)
}

// TestK2TheChainCallsTheMeasuredSymbols asserts the three symbols and the
// three placements, before any digest is compared.
//
// It reads the plans and not the resolution table, which means it is a check
// on what this package SAYS it calls and not on what it calls: K3 measured
// that exchanging a plan's Symbol for a sibling's leaves the answer unchanged,
// because every call passes an address the table resolved. So this states the
// package's own account of itself, and it also states the placements: the receiver's ADDRESS
// in the self register for both calls, and an indirect result for finalize
// only.
func TestK2TheChainCallsTheMeasuredSymbols(t *testing.T) {
	for _, row := range []struct {
		what   string
		plan   *swiftcall.Plan
		symbol string
	}{
		{"SHA256.init()", &planSHA256Init, "$s9CryptoKit6SHA256VACycfC"},
		{"SHA256.update(bufferPointer:)", &planSHA256Update, "$s9CryptoKit6SHA256V6update13bufferPointerySW_tF"},
		{"SHA256.finalize()", &planSHA256Finalize, "$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF"},
		{"SHA256 metadata", &planSHA256Metadata, "$s9CryptoKit6SHA256VMa"},
		{"SHA256Digest metadata", &planOwnedMetadataSHA256Digest, "$s9CryptoKit12SHA256DigestVMa"},
	} {
		if row.plan.Symbol != row.symbol {
			t.Errorf("%s calls %s, want %s", row.what, row.plan.Symbol, row.symbol)
		}
	}
	if planSHA256Init.Self != swiftcall.SelfMetatype {
		t.Errorf("the initializer's self kind is %v, want SelfMetatype", planSHA256Init.Self)
	}
	if !planSHA256Init.IndirectResult {
		t.Error("the initializer does not declare an indirect result; a resilient struct's initializer " +
			"writes through x8 whatever its run-time size, because the caller cannot know that size")
	}
	if planSHA256Update.Self != swiftcall.SelfPointer {
		t.Errorf("update's self kind is %v, want SelfPointer: a mutating method's self is the ADDRESS "+
			"of the caller's storage", planSHA256Update.Self)
	}
	if planSHA256Update.IndirectResult {
		t.Error("update declares an indirect result; it answers Void")
	}
	if len(planSHA256Update.Args) != 2 {
		t.Errorf("update places %d arguments, want 2: an UnsafeRawBufferPointer is two words, "+
			"and the second is an END POINTER", len(planSHA256Update.Args))
	}
	if planSHA256Finalize.Self != swiftcall.SelfPointer {
		t.Errorf("finalize's self kind is %v, want SelfPointer", planSHA256Finalize.Self)
	}
	if !planSHA256Finalize.IndirectResult {
		t.Error("finalize does not declare an indirect result")
	}
}

// TestK2NothingMaySkipOnAHostThatHasCryptoKit keeps K1's rule true for what K2
// added: on a host whose CryptoKit opens, every K2 gate must run.
//
// K1's own anti-skip test asserts the preconditions of the skips the package
// could take when K1 landed. This asserts the one K2 adds — that the chain
// itself opens and answers — because a value chain that failed to construct
// would make every gate above fail at k1Open's Fatalf rather than skip, and a
// reader is owed the statement that the skip path was checked too.
func TestK2NothingMaySkipOnAHostThatHasCryptoKit(t *testing.T) {
	present, why := cryptoKitPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: dlopen(%s) failed: %v", cryptoKitFramework, why)
	}
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit, so the K2 oracle would be "+
			"unavailable and the only expectations left would be the two written in this file: %v", err)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("CryptoKit is present and the generated package did not open against it: %v", err)
	}
	defer h.Close()
	s, err := h.NewSHA256()
	if err != nil {
		t.Fatalf("CryptoKit is present and SHA256 did not construct: %v", err)
	}
	defer s.Close()
	d, err := s.Finalize()
	if err != nil {
		t.Fatalf("CryptoKit is present and finalize did not answer: %v", err)
	}
	defer d.Close()
	t.Logf("the chain constructs, updates and answers on this host, so no K2 gate may skip")
}

// k2Digest runs the whole chain once and returns the digest as lowercase hex.
func k2Digest(t *testing.T, h *Handle, chunks [][]byte) string {
	t.Helper()
	s, err := h.NewSHA256()
	if err != nil {
		t.Fatalf("NewSHA256: %v", err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Errorf("SHA256.Close: %v", err)
		}
	}()
	for i, c := range chunks {
		if err := s.Update(c); err != nil {
			t.Fatalf("Update %d of %d: %v", i, len(chunks), err)
		}
	}
	return k2Finalize(t, s)
}

// k2Finalize answers one digest as lowercase hex, and closes the digest value.
func k2Finalize(t *testing.T, s *SHA256) string {
	t.Helper()
	d, err := s.Finalize()
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	defer func() {
		if err := d.Close(); err != nil {
			t.Errorf("SHA256Digest.Close: %v", err)
		}
	}()
	raw, err := d.StorageBytes()
	if err != nil {
		t.Fatalf("StorageBytes: %v", err)
	}
	return hex.EncodeToString(raw)
}

// k2SwiftOracle compiles and runs a Swift program on this host that hashes the
// same chunk lists through the same three declarations, and returns one hex
// digest per case.
//
// It reaches the digest's bytes through withUnsafeBytes, which is the route
// the .swiftinterface sanctions. That makes it an independent check on the raw
// storage read the Go side makes, and not only an independent check on the
// hash: if a future CryptoKit put something other than the digest at offset
// zero, these two would disagree.
//
// It is a hard failure and never a skip when swiftc is absent.
func k2SwiftOracle(t *testing.T, cases []k2Case) []string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit, so this gate would compare "+
			"a published constant against itself: %v", err)
	}
	var src strings.Builder
	src.WriteString("import CryptoKit\n")
	src.WriteString(k2PatternSwift)
	src.WriteString(`
let hexdigits = Array("0123456789abcdef")

func hex(_ bytes: [UInt8]) -> String {
	var s = ""
	for b in bytes {
		s.append(hexdigits[Int(b >> 4)])
		s.append(hexdigits[Int(b & 15)])
	}
	return s
}

func digest(_ chunks: [[UInt8]]) -> String {
	var h = SHA256()
	for c in chunks {
		c.withUnsafeBytes { h.update(bufferPointer: $0) }
	}
	return hex(h.finalize().withUnsafeBytes { Array($0) })
}
`)
	fmt.Fprintf(&src, "let big = pattern(%d)\n", k2BigSize)
	for _, c := range cases {
		fmt.Fprintf(&src, "print(digest(%s))\n", c.swift)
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
		t.Fatalf("run the K2 Swift oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("the Swift oracle printed %d lines for %d cases:\n%s", len(lines), len(cases), out)
	}
	return lines
}

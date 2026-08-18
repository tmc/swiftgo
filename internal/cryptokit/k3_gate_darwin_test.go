//go:build darwin

// The K3 gate: the value chain generalizing to a FAMILY.
//
// K2 measured one incremental hasher and admitted one type by name. That
// leaves an ambiguity the K2 gate cannot resolve on its own: a chain that
// works for SHA256 may be working because the generator understood the SHAPE —
// a resilient struct constructed indirectly, mutated in place through the self
// register, answering another resilient value — or because SHA256's particular
// sizes happened to fall out right. Those two readings differ in exactly one
// observable, and it is the one this file supplies: two more types of the same
// declared shape and DIFFERENT sizes, admitted by name and by nothing else.
//
// SHA384 and SHA512 are the right second and third cases rather than any two
// types, for three reasons.
//
//   - Their declarations are byte-identical to SHA256's up to the type name:
//     the same init, the same update(bufferPointer:), the same finalize()
//     through a per-type Digest alias. So nothing about the ADMISSION changed,
//     and a failure here is about the shape and not about a new spelling.
//   - Their digests are 48 and 64 bytes where SHA256's is 32, and their
//     internal block is 128 bytes where SHA256's is 64. A binding that had
//     baked in any of SHA256's four sizes goes red here and cannot go red in
//     K2.
//   - SHA-384 IS a truncated SHA-512 with a different initial vector. That is
//     the sharpest available discriminator between "the right symbol was
//     called" and "a plausible number of bytes came back", and
//     [TestK3SHA384IsNotATruncatedSHA512] spends it.
//
// The oracles are K2's, unchanged in kind: the published FIPS 180-4 vectors,
// a Swift program compiled and run on this host, and Go's own crypto/sha512.
// Nothing here may skip on a host that has CryptoKit.
package cryptokit

import (
	"bytes"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// The published vectors, from FIPS 180-4's SHA-384 and SHA-512 examples and
// from the empty message. They are constants here for K2's reason: the
// constant is the one expectation in this file that neither swiftgo nor Swift
// produced.
//
// The two-block message is the 112-byte one the standard uses for the 1024-bit
// block family, not the 56-byte one K2 uses: SHA-384 and SHA-512 compress 128
// bytes at a time, so K2's message is a SINGLE block for them and would not
// exercise a second compression round at all.
const (
	nist384Empty    = "38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b"
	nist384ABC      = "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7"
	nist384TwoBlock = "09330c33f71147e83d192fc782cd1b4753111b173b3b05d22fa08086e3b0f712fcc7c71a557e2db966c3e9fa91746039"

	nist512Empty    = "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e"
	nist512ABC      = "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f"
	nist512TwoBlock = "8e959b75dae313da8cf4f72814fc143f8f7779c6eb9f7fa17299aeadb6889018501d289e4900f7e4331b99dec4b5433ac7d329eeb6dd26545e96e55b874be909"
)

// k3TwoBlockMessage is FIPS 180-4's 896-bit example: 112 bytes, one byte past
// the point where the length padding no longer fits alongside the message in a
// 128-byte block, so hashing it takes two compression rounds.
const k3TwoBlockMessage = "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmnhijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu"

// A k3Hasher is what the two generated chains have in common at the point this
// gate uses them. Each generated type declares these methods on its own; the
// interface exists here and not in the generated package, because the
// generator makes no claim that two chains are related.
type k3Hasher interface {
	Update([]byte) error
	Close() error
}

// A k3DigestValue is the same for the value a chain answers.
type k3DigestValue interface {
	Size() (int, error)
	StorageBytes() ([]byte, error)
	Close() error
}

// A k3Family is one hash function, named on both sides of every comparison.
type k3Family struct {
	// name is the Swift type's name, and is used to build the Swift
	// oracle's source as well as to name failures.
	name string
	// blockBytes is the compression block this function uses, and is what
	// the split cases below are placed around.
	blockBytes int
	// goSum is the Go standard library's answer for a whole message.
	goSum func([]byte) []byte
	// begin constructs one hasher through the generated binding.
	begin func(*Handle) (k3Hasher, error)
	// finalize answers the digest of a hasher begin produced.
	finalize func(k3Hasher) (k3DigestValue, error)
	// digestByteCount is the framework's own byteCount for the digest
	// type, which K1 binds and which K2's storage gate compares against
	// the value witness table's size.
	digestByteCount func(*Handle) (int, error)
	// empty, abc and twoBlock are the published vectors.
	empty, abc, twoBlock string
}

// k3Families is the pair K3 adds. SHA256 is deliberately NOT here: it has its
// own gate, and repeating it would make this file's pass depend on the type
// whose success is the thing in question.
func k3Families() []k3Family {
	return []k3Family{
		{
			name:       "SHA384",
			blockBytes: 128,
			goSum:      func(b []byte) []byte { s := sha512.Sum384(b); return s[:] },
			begin: func(h *Handle) (k3Hasher, error) {
				return h.NewSHA384()
			},
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*SHA384).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.SHA384DigestByteCount() },
			empty:           nist384Empty,
			abc:             nist384ABC,
			twoBlock:        nist384TwoBlock,
		},
		{
			name:       "SHA512",
			blockBytes: 128,
			goSum:      func(b []byte) []byte { s := sha512.Sum512(b); return s[:] },
			begin: func(h *Handle) (k3Hasher, error) {
				return h.NewSHA512()
			},
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*SHA512).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.SHA512DigestByteCount() },
			empty:           nist512Empty,
			abc:             nist512ABC,
			twoBlock:        nist512TwoBlock,
		},
	}
}

// k3Case is one message and the chunks Go feeds to update, with the Swift
// spelling of the same chunks.
type k3Case struct {
	name   string
	chunks [][]byte
	nist   func(k3Family) string
	swift  string
}

// k3Cases builds the case list for a family. It is a function of the family
// only through the published vectors and the block size: the messages
// themselves are the same for both, which is what lets one Swift oracle answer
// for both types in one program.
func k3Cases() []k3Case {
	cases := []k3Case{
		{
			name:   "the empty message, with no update at all",
			chunks: nil,
			nist:   func(f k3Family) string { return f.empty },
			swift:  "[]",
		},
		{
			name:   `"abc", as one update`,
			chunks: [][]byte{[]byte("abc")},
			nist:   func(f k3Family) string { return f.abc },
			swift:  `[Array("abc".utf8)]`,
		},
		{
			name:   `"abc", as three updates`,
			chunks: [][]byte{[]byte("a"), []byte("b"), []byte("c")},
			nist:   func(f k3Family) string { return f.abc },
			swift:  `[Array("a".utf8), Array("b".utf8), Array("c".utf8)]`,
		},
		{
			name:   "the FIPS 180-4 896-bit message, as one update",
			chunks: [][]byte{[]byte(k3TwoBlockMessage)},
			nist:   func(f k3Family) string { return f.twoBlock },
			swift:  `[Array(` + fmt.Sprintf("%q", k3TwoBlockMessage) + `.utf8)]`,
		},
		{
			name:   "the FIPS 180-4 896-bit message, split inside the first 128-byte block",
			chunks: [][]byte{[]byte(k3TwoBlockMessage[:70]), []byte(k3TwoBlockMessage[70:])},
			nist:   func(f k3Family) string { return f.twoBlock },
			swift: `[Array(` + fmt.Sprintf("%q", k3TwoBlockMessage[:70]) + `.utf8), Array(` +
				fmt.Sprintf("%q", k3TwoBlockMessage[70:]) + `.utf8)]`,
		},
	}

	// A message long enough to need several compression rounds, in chunks
	// that are never a multiple of 128, so a partial block is carried
	// across almost every call.
	big := k2PatternBytes(k3BigSize)
	var chunks [][]byte
	var swift []string
	off, step := 0, 1
	for off < len(big) {
		n := 1021*step + 3
		if off+n > len(big) {
			n = len(big) - off
		}
		chunks = append(chunks, big[off:off+n])
		swift = append(swift, fmt.Sprintf("Array(big[%d..<%d])", off, off+n))
		off += n
		step++
	}
	if len(chunks) < 10 {
		t := len(chunks)
		panic(fmt.Sprintf("the long case makes %d updates, which is not several", t))
	}
	cases = append(cases, k3Case{
		name:   fmt.Sprintf("%d bytes of pattern, as %d uneven updates", len(big), len(chunks)),
		chunks: chunks,
		nist:   func(k3Family) string { return "" },
		swift:  "[" + strings.Join(swift, ", ") + "]",
	})
	return cases
}

// k3BigSize is one mebibyte. It is smaller than K2's four, because this gate
// runs the whole case list twice and the Swift oracle builds the same bytes a
// third and fourth time; the property under test is that a partial block
// survives many calls, and a mebibyte in uneven chunks makes several hundred
// of them.
const k3BigSize = 1 << 20

// TestK3TheFamilyAgreesWithNISTAndWithSwift is the gate.
//
// Every digest is computed by the GENERATED binding for its own type. The
// three expectations are independent of each other, and two of them are
// independent of swiftgo.
func TestK3TheFamilyAgreesWithNISTAndWithSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	cases := k3Cases()
	families := k3Families()
	oracle := k3SwiftOracle(t, families, cases)

	for fi, f := range families {
		t.Run(f.name, func(t *testing.T) {
			for i, c := range cases {
				got := k3HexDigest(t, h, f, c.chunks)
				message := bytes.Join(c.chunks, nil)
				goSum := hex.EncodeToString(f.goSum(message))

				t.Logf("%-70s Go+CryptoKit %s", c.name, got)
				if want := c.nist(f); want != "" {
					if got != want {
						t.Errorf("%s/%s: Go+CryptoKit = %s, published NIST vector = %s", f.name, c.name, got, want)
					}
				}
				if want := oracle[fi][i]; got != want {
					t.Errorf("%s/%s: Go+CryptoKit = %s, Swift on this host = %s", f.name, c.name, got, want)
				}
				if got != goSum {
					t.Errorf("%s/%s: Go+CryptoKit = %s, Go crypto/sha512 = %s", f.name, c.name, got, goSum)
				}
			}
		})
	}
}

// TestK3SHA384IsNotATruncatedSHA512 is the discriminator between calling the
// right symbol and returning a plausible number of bytes.
//
// SHA-384 is SHA-512's compression function under a different initial vector,
// truncated to 48 bytes. So if the SHA384 chain were in fact driving SHA-512's
// symbols — the copy-and-rename defect a family invites, and the one thing K2
// with its single type could not have caught — the answer would be exactly the
// first 48 bytes of the SHA-512 digest. It is not, and it is not for a reason
// that is a property of the standard rather than of this host.
//
// The assertion is stated in the direction that fails: the prefix must
// DISAGREE. Asserting the SHA-384 value alone would already be checked above;
// what this adds is the statement of which wrong answer was ruled out.
func TestK3SHA384IsNotATruncatedSHA512(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	families := k3Families()
	for _, message := range [][]byte{nil, []byte("abc"), []byte(k3TwoBlockMessage)} {
		d384 := k3HexDigest(t, h, families[0], [][]byte{message})
		d512 := k3HexDigest(t, h, families[1], [][]byte{message})
		if len(d384) != 96 || len(d512) != 128 {
			t.Fatalf("%d bytes: the digests are %d and %d hex characters, want 96 and 128",
				len(message), len(d384), len(d512))
		}
		if d384 == d512[:96] {
			t.Errorf("%d bytes: the SHA384 chain answered the first 48 bytes of the SHA512 digest (%s), "+
				"so it is driving SHA-512's symbols and not SHA-384's", len(message), d384)
		}
		t.Logf("%3d bytes: SHA384 %s... differs from SHA512's first 48 bytes %s...",
			len(message), d384[:24], d512[:24])
	}
}

// TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports is K2's storage
// gate over the two new types, and it is the assertion a family needs most.
//
// K2 established that the value witness table's size and the framework's
// byteCount agree for SHA256Digest, and named Insecure.SHA1Digest as the
// counterexample inside this same framework where they do NOT — 24 bytes of
// storage for a 20-byte digest. That makes "size is byteCount" a per-type
// measurement, so it is measured per type here rather than inherited.
//
// The three sizes must also be different from each other. A binding that read
// 32 bytes out of every digest would pass K2 exactly and produce a truncated
// answer here, and stating the distinctness says so out loud.
func TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	seen := map[int]string{}
	for _, f := range k3Families() {
		t.Run(f.name, func(t *testing.T) {
			byteCount, err := f.digestByteCount(h)
			if err != nil {
				t.Fatalf("%sDigestByteCount: %v", f.name, err)
			}
			x, err := f.begin(h)
			if err != nil {
				t.Fatalf("New%s: %v", f.name, err)
			}
			defer x.Close()
			d, err := f.finalize(x)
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
			t.Logf("%sDigest: value witness size %d, framework byteCount %d, StorageBytes %d",
				f.name, size, byteCount, len(raw))
			if size != byteCount {
				t.Errorf("%sDigest: the value witness table reports size %d and the framework reports "+
					"byteCount %d; the storage read is only the digest while those agree, and "+
					"Insecure.SHA1Digest is a type in this same framework where they do not",
					f.name, size, byteCount)
			}
			if len(raw) != size {
				t.Errorf("%sDigest: StorageBytes returned %d bytes for a value of size %d", f.name, len(raw), size)
			}
			if other, dup := seen[size]; dup {
				t.Errorf("%sDigest and %sDigest both report size %d; the point of this family is that "+
					"they do not", f.name, other, size)
			}
			seen[size] = f.name
		})
	}
}

// TestK3EachChainCallsItsOwnSymbols asserts, before any digest is compared,
// that the ten plans name ten distinct symbols and that each names its own
// type.
//
// WHAT IT DOES NOT ASSERT is worth more than what it does. A plan's Symbol
// field is not what the call jumps to: the generated package resolves every
// name ONCE, in the table Open fills in, and each call passes the resolved
// address alongside its plan. K3's teeth established that by measurement —
// a mutant with all four of SHA384's plan symbols replaced by SHA512's kept
// answering SHA-384 — so this test is a check on the package's account of
// itself and NOT on which function runs. What that is caught by is
// [TestK3TheFamilyAgreesWithNISTAndWithSwift] and
// [TestK3SHA384IsNotATruncatedSHA512], against the resolution table.
//
// It is the only check here that runs on a host without CryptoKit, because it
// reads the generated plans and makes no call.
func TestK3EachChainCallsItsOwnSymbols(t *testing.T) {
	for _, row := range []struct {
		what   string
		plan   *swiftcall.Plan
		symbol string
	}{
		{"SHA384.init()", &planSHA384Init, "$s9CryptoKit6SHA384VACycfC"},
		{"SHA384.update(bufferPointer:)", &planSHA384Update, "$s9CryptoKit6SHA384V6update13bufferPointerySW_tF"},
		{"SHA384.finalize()", &planSHA384Finalize, "$s9CryptoKit6SHA384V8finalizeAA0C6DigestVyF"},
		{"SHA384 metadata", &planSHA384Metadata, "$s9CryptoKit6SHA384VMa"},
		{"SHA384Digest metadata", &planOwnedMetadataSHA384Digest, "$s9CryptoKit12SHA384DigestVMa"},

		{"SHA512.init()", &planSHA512Init, "$s9CryptoKit6SHA512VACycfC"},
		{"SHA512.update(bufferPointer:)", &planSHA512Update, "$s9CryptoKit6SHA512V6update13bufferPointerySW_tF"},
		{"SHA512.finalize()", &planSHA512Finalize, "$s9CryptoKit6SHA512V8finalizeAA0C6DigestVyF"},
		{"SHA512 metadata", &planSHA512Metadata, "$s9CryptoKit6SHA512VMa"},
		{"SHA512Digest metadata", &planOwnedMetadataSHA512Digest, "$s9CryptoKit12SHA512DigestVMa"},
	} {
		if row.plan.Symbol != row.symbol {
			t.Errorf("%s calls %s, want %s", row.what, row.plan.Symbol, row.symbol)
		}
	}

	// The placements are the ones K2 measured, restated per type: a
	// resilient struct's initializer answers through x8 whatever its
	// run-time size, a mutating method's self is the ADDRESS of the
	// caller's storage, and update answers Void while finalize does not.
	for _, row := range []struct {
		name                   string
		init, update, finalize *swiftcall.Plan
	}{
		{"SHA384", &planSHA384Init, &planSHA384Update, &planSHA384Finalize},
		{"SHA512", &planSHA512Init, &planSHA512Update, &planSHA512Finalize},
	} {
		if row.init.Self != swiftcall.SelfMetatype {
			t.Errorf("%s.init's self kind is %v, want SelfMetatype", row.name, row.init.Self)
		}
		if !row.init.IndirectResult {
			t.Errorf("%s.init does not declare an indirect result", row.name)
		}
		if row.update.Self != swiftcall.SelfPointer {
			t.Errorf("%s.update's self kind is %v, want SelfPointer", row.name, row.update.Self)
		}
		if row.update.IndirectResult {
			t.Errorf("%s.update declares an indirect result; it answers Void", row.name)
		}
		if len(row.update.Args) != 2 {
			t.Errorf("%s.update places %d arguments, want 2: an UnsafeRawBufferPointer is two words, "+
				"and the second is an END POINTER", row.name, len(row.update.Args))
		}
		if row.finalize.Self != swiftcall.SelfPointer {
			t.Errorf("%s.finalize's self kind is %v, want SelfPointer", row.name, row.finalize.Self)
		}
		if !row.finalize.IndirectResult {
			t.Errorf("%s.finalize does not declare an indirect result", row.name)
		}
	}

	// Distinctness across all three chains, SHA256 included. This is the
	// assertion that a copy-and-rename left nothing behind, and it is
	// stated over the plans rather than over the digests because it holds
	// on a host with no CryptoKit at all.
	symbols := map[string]string{}
	for _, p := range []*swiftcall.Plan{
		&planSHA256Init, &planSHA256Update, &planSHA256Finalize, &planSHA256Metadata, &planOwnedMetadataSHA256Digest,
		&planSHA384Init, &planSHA384Update, &planSHA384Finalize, &planSHA384Metadata, &planOwnedMetadataSHA384Digest,
		&planSHA512Init, &planSHA512Update, &planSHA512Finalize, &planSHA512Metadata, &planOwnedMetadataSHA512Digest,
	} {
		if _, dup := symbols[p.Symbol]; dup {
			t.Errorf("%s is named by two plans in the three chains", p.Symbol)
		}
		symbols[p.Symbol] = p.Symbol
	}
	if len(symbols) != 15 {
		t.Errorf("the three chains name %d distinct symbols, want 15", len(symbols))
	}
}

// TestK3NothingMaySkipOnAHostThatHasCryptoKit keeps K1's rule true for what K3
// adds: on a host whose CryptoKit opens, both new chains must construct and
// answer.
func TestK3NothingMaySkipOnAHostThatHasCryptoKit(t *testing.T) {
	present, why := cryptoKitPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: dlopen(%s) failed: %v", cryptoKitFramework, why)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("CryptoKit is present and the generated package did not open against it: %v", err)
	}
	defer h.Close()
	for _, f := range k3Families() {
		x, err := f.begin(h)
		if err != nil {
			t.Fatalf("CryptoKit is present and %s did not construct: %v", f.name, err)
		}
		d, err := f.finalize(x)
		if err != nil {
			x.Close()
			t.Fatalf("CryptoKit is present and %s.finalize did not answer: %v", f.name, err)
		}
		d.Close()
		x.Close()
		t.Logf("%s constructs and answers on this host, so no K3 gate may skip", f.name)
	}
}

// k3HexDigest runs one family's whole chain once and returns the digest as
// lowercase hex.
func k3HexDigest(t *testing.T, h *Handle, f k3Family, chunks [][]byte) string {
	t.Helper()
	x, err := f.begin(h)
	if err != nil {
		t.Fatalf("New%s: %v", f.name, err)
	}
	defer func() {
		if err := x.Close(); err != nil {
			t.Errorf("%s.Close: %v", f.name, err)
		}
	}()
	for i, c := range chunks {
		if err := x.Update(c); err != nil {
			t.Fatalf("%s.Update %d of %d: %v", f.name, i, len(chunks), err)
		}
	}
	d, err := f.finalize(x)
	if err != nil {
		t.Fatalf("%s.Finalize: %v", f.name, err)
	}
	defer func() {
		if err := d.Close(); err != nil {
			t.Errorf("%sDigest.Close: %v", f.name, err)
		}
	}()
	raw, err := d.StorageBytes()
	if err != nil {
		t.Fatalf("%sDigest.StorageBytes: %v", f.name, err)
	}
	return hex.EncodeToString(raw)
}

// k3SwiftOracle compiles and runs one Swift program that hashes every case
// with every family, through the same declarations, and returns one hex digest
// per family per case.
//
// It reaches each digest's bytes through withUnsafeBytes, the route the
// .swiftinterface sanctions, so it is an independent check on the raw storage
// read the Go side makes and not only on the hash.
//
// It is a hard failure and never a skip when swiftc is absent.
func k3SwiftOracle(t *testing.T, families []k3Family, cases []k3Case) [][]string {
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

func digest<H: HashFunction>(_ h0: H, _ chunks: [[UInt8]]) -> String {
	var h = h0
	for c in chunks {
		c.withUnsafeBytes { h.update(bufferPointer: $0) }
	}
	return hex(h.finalize().withUnsafeBytes { Array($0) })
}
`)
	fmt.Fprintf(&src, "let big = pattern(%d)\n", k3BigSize)
	for _, f := range families {
		for _, c := range cases {
			fmt.Fprintf(&src, "print(digest(%s(), %s))\n", f.name, c.swift)
		}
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
		t.Fatalf("run the K3 Swift oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(families)*len(cases) {
		t.Fatalf("the Swift oracle printed %d lines for %d families of %d cases:\n%s",
			len(lines), len(families), len(cases), out)
	}
	answers := make([][]string, len(families))
	for i := range families {
		answers[i] = lines[i*len(cases) : (i+1)*len(cases)]
	}
	return answers
}

//go:build darwin

package cryptokit

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func k5InsecureFamilies() []k3Family {
	return []k3Family{
		{
			name: "Insecure.SHA1", blockBytes: 64,
			goSum: func(b []byte) []byte { sum := sha1.Sum(b); return sum[:] },
			begin: func(h *Handle) (k3Hasher, error) { return h.NewInsecureSHA1() },
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*InsecureSHA1).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.InsecureSHA1DigestByteCount() },
		},
		{
			name: "Insecure.MD5", blockBytes: 64,
			goSum: func(b []byte) []byte { sum := md5.Sum(b); return sum[:] },
			begin: func(h *Handle) (k3Hasher, error) { return h.NewInsecureMD5() },
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*InsecureMD5).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.InsecureMD5DigestByteCount() },
		},
	}
}

// TestK5InsecureHashesAgreeWithGoAndSwift calls both nested value chains over
// empty, single-update, split-update and long messages. The standard library
// and a freshly compiled Swift program are independent oracles.
func TestK5InsecureHashesAgreeWithGoAndSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	all := k3Cases()
	cases := []k3Case{all[0], all[1], all[2], all[len(all)-1]}
	families := k5InsecureFamilies()
	swift := k3SwiftOracle(t, families, cases)
	for fi, family := range families {
		t.Run(family.name, func(t *testing.T) {
			for ci, test := range cases {
				got := k5HexDigest(t, h, family, test.chunks)
				message := bytes.Join(test.chunks, nil)
				goWant := hex.EncodeToString(family.goSum(message))
				if got != goWant {
					t.Errorf("%s/%s: CryptoKit = %s, Go = %s", family.name, test.name, got, goWant)
				}
				if got != swift[fi][ci] {
					t.Errorf("%s/%s: Go binding = %s, Swift = %s", family.name, test.name, got, swift[fi][ci])
				}
			}
		})
	}
}

// TestK5InsecureCountsAndStorageMatchSwift calls all six newly admitted
// static getters and checks each digest buffer against its own value witness
// table. SHA1Digest is the discriminating case: 20 logical bytes occupy 24
// bytes of resilient storage.
func TestK5InsecureCountsAndStorageMatchSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	getters := []struct {
		name string
		call func() (int, error)
	}{
		{"Insecure.SHA1.blockByteCount", h.InsecureSHA1BlockByteCount},
		{"Insecure.SHA1.byteCount", h.InsecureSHA1ByteCount},
		{"Insecure.MD5.blockByteCount", h.InsecureMD5BlockByteCount},
		{"Insecure.MD5.byteCount", h.InsecureMD5ByteCount},
		{"Insecure.SHA1Digest.byteCount", h.InsecureSHA1DigestByteCount},
		{"Insecure.MD5Digest.byteCount", h.InsecureMD5DigestByteCount},
	}
	swift := k5SwiftFacts(t)
	for i, getter := range getters {
		got, err := getter.call()
		if err != nil {
			t.Fatalf("%s: %v", getter.name, err)
		}
		if got != swift[i] {
			t.Errorf("%s = %d, Swift = %d", getter.name, got, swift[i])
		}
	}

	for i, family := range k5InsecureFamilies() {
		x, err := family.begin(h)
		if err != nil {
			t.Fatalf("New%s: %v", family.name, err)
		}
		digest, err := family.finalize(x)
		if err != nil {
			x.Close()
			t.Fatalf("%s.Finalize: %v", family.name, err)
		}
		size, err := digest.Size()
		if err != nil {
			t.Fatalf("%sDigest.Size: %v", family.name, err)
		}
		raw, err := digest.StorageBytes()
		if err != nil {
			t.Fatalf("%sDigest.StorageBytes: %v", family.name, err)
		}
		if err := digest.Close(); err != nil {
			t.Errorf("%sDigest.Close: %v", family.name, err)
		}
		if err := x.Close(); err != nil {
			t.Errorf("%s.Close: %v", family.name, err)
		}
		if size != swift[len(getters)+i] || len(raw) != size {
			t.Errorf("%sDigest: VWT size %d, Swift MemoryLayout size %d, storage bytes %d",
				family.name, size, swift[len(getters)+i], len(raw))
		}
	}
}

// TestK5InsecurePlansNameTheirOwnSymbols freezes the twelve admitted entry
// points and the four metadata accessors needed to call them.
func TestK5InsecurePlansNameTheirOwnSymbols(t *testing.T) {
	tests := []struct {
		name  string
		plans []*swiftcall.Plan
		want  []string
	}{
		{
			"Insecure.SHA1",
			[]*swiftcall.Plan{
				&planInsecureSHA1BlockByteCount, &planInsecureSHA1ByteCount,
				&planInsecureSHA1DigestByteCount, &planInsecureSHA1Init,
				&planInsecureSHA1Update, &planInsecureSHA1Finalize,
				&planInsecureSHA1Metadata, &planOwnedMetadataInsecureSHA1Digest,
			},
			[]string{
				"$s9CryptoKit8InsecureO4SHA1V14blockByteCountSivgZ",
				"$s9CryptoKit8InsecureO4SHA1V9byteCountSivgZ",
				"$s9CryptoKit8InsecureO10SHA1DigestV9byteCountSivgZ",
				"$s9CryptoKit8InsecureO4SHA1VAEycfC",
				"$s9CryptoKit8InsecureO4SHA1V6update13bufferPointerySW_tF",
				"$s9CryptoKit8InsecureO4SHA1V8finalizeAC0D6DigestVyF",
				"$s9CryptoKit8InsecureO4SHA1VMa",
				"$s9CryptoKit8InsecureO10SHA1DigestVMa",
			},
		},
		{
			"Insecure.MD5",
			[]*swiftcall.Plan{
				&planInsecureMD5BlockByteCount, &planInsecureMD5ByteCount,
				&planInsecureMD5DigestByteCount, &planInsecureMD5Init,
				&planInsecureMD5Update, &planInsecureMD5Finalize,
				&planInsecureMD5Metadata, &planOwnedMetadataInsecureMD5Digest,
			},
			[]string{
				"$s9CryptoKit8InsecureO3MD5V14blockByteCountSivgZ",
				"$s9CryptoKit8InsecureO3MD5V9byteCountSivgZ",
				"$s9CryptoKit8InsecureO9MD5DigestV9byteCountSivgZ",
				"$s9CryptoKit8InsecureO3MD5VAEycfC",
				"$s9CryptoKit8InsecureO3MD5V6update13bufferPointerySW_tF",
				"$s9CryptoKit8InsecureO3MD5V8finalizeAC0D6DigestVyF",
				"$s9CryptoKit8InsecureO3MD5VMa",
				"$s9CryptoKit8InsecureO9MD5DigestVMa",
			},
		},
	}
	seen := make(map[string]string)
	for _, test := range tests {
		for i, plan := range test.plans {
			if plan.Symbol != test.want[i] {
				t.Errorf("%s plan %d symbol %s, want %s", test.name, i, plan.Symbol, test.want[i])
			}
			if other, ok := seen[plan.Symbol]; ok {
				t.Errorf("%s and %s share symbol %s", test.name, other, plan.Symbol)
			}
			seen[plan.Symbol] = test.name
		}
		if test.plans[3].Self != swiftcall.SelfMetatype || !test.plans[3].IndirectResult {
			t.Errorf("%s.init plan = self %v, indirect %t", test.name, test.plans[3].Self, test.plans[3].IndirectResult)
		}
		if test.plans[4].Self != swiftcall.SelfPointer || test.plans[4].IndirectResult || len(test.plans[4].Args) != 2 {
			t.Errorf("%s.update plan = self %v, indirect %t, args %d",
				test.name, test.plans[4].Self, test.plans[4].IndirectResult, len(test.plans[4].Args))
		}
		if test.plans[5].Self != swiftcall.SelfPointer || !test.plans[5].IndirectResult {
			t.Errorf("%s.finalize plan = self %v, indirect %t", test.name, test.plans[5].Self, test.plans[5].IndirectResult)
		}
	}
	if len(seen) != 16 {
		t.Errorf("nested chains name %d distinct symbols, want 16", len(seen))
	}
}

func k5HexDigest(t *testing.T, h *Handle, family k3Family, chunks [][]byte) string {
	t.Helper()
	x, err := family.begin(h)
	if err != nil {
		t.Fatalf("New%s: %v", family.name, err)
	}
	defer x.Close()
	for i, chunk := range chunks {
		if err := x.Update(chunk); err != nil {
			t.Fatalf("%s.Update %d of %d: %v", family.name, i, len(chunks), err)
		}
	}
	digest, err := family.finalize(x)
	if err != nil {
		t.Fatalf("%s.Finalize: %v", family.name, err)
	}
	defer digest.Close()
	raw, err := digest.StorageBytes()
	if err != nil {
		t.Fatalf("%sDigest.StorageBytes: %v", family.name, err)
	}
	n, err := family.digestByteCount(h)
	if err != nil {
		t.Fatalf("%sDigest.byteCount: %v", family.name, err)
	}
	if n < 0 || n > len(raw) {
		t.Fatalf("%sDigest.byteCount = %d for %d storage bytes", family.name, n, len(raw))
	}
	return hex.EncodeToString(raw[:n])
}

func k5SwiftFacts(t *testing.T) []int {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit: %v", err)
	}
	const source = `import CryptoKit
print(Insecure.SHA1.blockByteCount)
print(Insecure.SHA1.byteCount)
print(Insecure.MD5.blockByteCount)
print(Insecure.MD5.byteCount)
print(Insecure.SHA1Digest.byteCount)
print(Insecure.MD5Digest.byteCount)
print(MemoryLayout<Insecure.SHA1Digest>.size)
print(MemoryLayout<Insecure.MD5Digest>.size)
`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-Onone", "-o", bin, path).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run the K5 Swift oracle: %v\n%s", err, out)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 8 {
		t.Fatalf("the Swift oracle printed %d fields, want 8:\n%s", len(fields), out)
	}
	values := make([]int, len(fields))
	for i, field := range fields {
		values[i], err = strconv.Atoi(field)
		if err != nil {
			t.Fatalf("Swift fact %d is %q: %v", i, field, err)
		}
	}
	return values
}

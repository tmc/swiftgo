//go:build darwin

package cryptokit

import (
	"bytes"
	"crypto/sha3"
	"encoding/hex"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func k4SHA3Families() []k3Family {
	return []k3Family{
		{
			name: "SHA3_256", blockBytes: 136,
			goSum: func(b []byte) []byte { sum := sha3.Sum256(b); return sum[:] },
			begin: func(h *Handle) (k3Hasher, error) { return h.NewSHA3_256() },
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*SHA3_256).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.SHA3_256DigestByteCount() },
		},
		{
			name: "SHA3_384", blockBytes: 104,
			goSum: func(b []byte) []byte { sum := sha3.Sum384(b); return sum[:] },
			begin: func(h *Handle) (k3Hasher, error) { return h.NewSHA3_384() },
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*SHA3_384).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.SHA3_384DigestByteCount() },
		},
		{
			name: "SHA3_512", blockBytes: 72,
			goSum: func(b []byte) []byte { sum := sha3.Sum512(b); return sum[:] },
			begin: func(h *Handle) (k3Hasher, error) { return h.NewSHA3_512() },
			finalize: func(x k3Hasher) (k3DigestValue, error) {
				return x.(*SHA3_512).Finalize()
			},
			digestByteCount: func(h *Handle) (int, error) { return h.SHA3_512DigestByteCount() },
		},
	}
}

// TestK4SHA3AgreesWithGoAndSwift calls every newly admitted initializer,
// update method, and finalizer. Go's FIPS 202 implementation and a fresh Swift
// program are independent oracles over the same messages.
func TestK4SHA3AgreesWithGoAndSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	all := k3Cases()
	cases := []k3Case{all[0], all[1], all[2], all[len(all)-1]}
	families := k4SHA3Families()
	swift := k3SwiftOracle(t, families, cases)
	for fi, family := range families {
		t.Run(family.name, func(t *testing.T) {
			for ci, test := range cases {
				got := k3HexDigest(t, h, family, test.chunks)
				message := bytes.Join(test.chunks, nil)
				goWant := hex.EncodeToString(family.goSum(message))
				if got != goWant {
					t.Errorf("%s/%s: CryptoKit = %s, crypto/sha3 = %s", family.name, test.name, got, goWant)
				}
				if got != swift[fi][ci] {
					t.Errorf("%s/%s: Go binding = %s, Swift = %s", family.name, test.name, got, swift[fi][ci])
				}
			}
		})
	}
}

// TestK4SHA3DigestStorageUsesEachTypesVWT rejects a family implementation
// that sizes every digest from one sibling's metadata.
func TestK4SHA3DigestStorageUsesEachTypesVWT(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	seen := make(map[int]string)
	for _, family := range k4SHA3Families() {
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
		byteCount, err := family.digestByteCount(h)
		if err != nil {
			t.Fatalf("%sDigest.byteCount: %v", family.name, err)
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
		if size != byteCount || len(raw) != size {
			t.Errorf("%sDigest: VWT size %d, byteCount %d, storage bytes %d", family.name, size, byteCount, len(raw))
		}
		if other, ok := seen[size]; ok {
			t.Errorf("%sDigest and %sDigest both use size %d", family.name, other, size)
		}
		seen[size] = family.name
	}
}

// TestK4SHA3PlansNameTheirOwnSymbols freezes the call shapes independently of
// runtime results. The execution gate above proves which resolved addresses
// are actually called.
func TestK4SHA3PlansNameTheirOwnSymbols(t *testing.T) {
	tests := []struct {
		name                   string
		init, update, finalize *swiftcall.Plan
		metadata, digest       *swiftcall.Plan
		symbols                [5]string
	}{
		{
			"SHA3_256", &planSHA3_256Init, &planSHA3_256Update, &planSHA3_256Finalize,
			&planSHA3_256Metadata, &planOwnedMetadataSHA3_256Digest,
			[5]string{"$s9CryptoKit8SHA3_256VACycfC", "$s9CryptoKit8SHA3_256V6update13bufferPointerySW_tF", "$s9CryptoKit8SHA3_256V8finalizeAA0C10_256DigestVyF", "$s9CryptoKit8SHA3_256VMa", "$s9CryptoKit14SHA3_256DigestVMa"},
		},
		{
			"SHA3_384", &planSHA3_384Init, &planSHA3_384Update, &planSHA3_384Finalize,
			&planSHA3_384Metadata, &planOwnedMetadataSHA3_384Digest,
			[5]string{"$s9CryptoKit8SHA3_384VACycfC", "$s9CryptoKit8SHA3_384V6update13bufferPointerySW_tF", "$s9CryptoKit8SHA3_384V8finalizeAA0C10_384DigestVyF", "$s9CryptoKit8SHA3_384VMa", "$s9CryptoKit14SHA3_384DigestVMa"},
		},
		{
			"SHA3_512", &planSHA3_512Init, &planSHA3_512Update, &planSHA3_512Finalize,
			&planSHA3_512Metadata, &planOwnedMetadataSHA3_512Digest,
			[5]string{"$s9CryptoKit8SHA3_512VACycfC", "$s9CryptoKit8SHA3_512V6update13bufferPointerySW_tF", "$s9CryptoKit8SHA3_512V8finalizeAA0C10_512DigestVyF", "$s9CryptoKit8SHA3_512VMa", "$s9CryptoKit14SHA3_512DigestVMa"},
		},
	}
	seen := make(map[string]string)
	for _, test := range tests {
		plans := []*swiftcall.Plan{test.init, test.update, test.finalize, test.metadata, test.digest}
		for i, plan := range plans {
			if plan.Symbol != test.symbols[i] {
				t.Errorf("%s plan %d symbol %s, want %s", test.name, i, plan.Symbol, test.symbols[i])
			}
			if other, ok := seen[plan.Symbol]; ok {
				t.Errorf("%s and %s share symbol %s", test.name, other, plan.Symbol)
			}
			seen[plan.Symbol] = test.name
		}
		if test.init.Self != swiftcall.SelfMetatype || !test.init.IndirectResult {
			t.Errorf("%s.init plan = self %v, indirect %t", test.name, test.init.Self, test.init.IndirectResult)
		}
		if test.update.Self != swiftcall.SelfPointer || test.update.IndirectResult || len(test.update.Args) != 2 {
			t.Errorf("%s.update plan = self %v, indirect %t, args %d", test.name, test.update.Self, test.update.IndirectResult, len(test.update.Args))
		}
		if test.finalize.Self != swiftcall.SelfPointer || !test.finalize.IndirectResult {
			t.Errorf("%s.finalize plan = self %v, indirect %t", test.name, test.finalize.Self, test.finalize.IndirectResult)
		}
	}
	if len(seen) != 15 {
		t.Errorf("SHA-3 chains name %d distinct symbols, want 15", len(seen))
	}
}

//go:build darwin

// The K8 gate: a String getter on an OWNED VALUE, read from Go.
//
// Every digest type in this package is an init-less resilient struct that a
// finalize call hands back; the generator used to bind such a type as bare
// storage (check, Size, StorageBytes, Close) and refuse every one of its
// properties under the blanket "property accessor is unresolved or
// unsupported". K8 binds the scalar and String getters of those types
// through the same getter plan a receiver property uses, and this gate is the
// differential witness for that route: description, read through the
// generated Description method, must equal what Swift prints for the same
// digest on this host, and must carry the published hex of the digest.
//
// Nothing here may skip on a host that has CryptoKit; that is K1's rule and
// [TestK8NothingMaySkipOnAHostThatHasCryptoKit] keeps it true for what K8
// adds.
package cryptokit

import (
	"os/exec"
	"strings"
	"testing"
)

// The published vectors for "abc", one per digest family this package binds.
//
//   - FIPS 180-4, SHA-256, SHA-384, SHA-512 and SHA-1 of "abc".
//   - RFC 1321, MD5 of "abc".
const (
	nistABCSHA384 = "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7"
	nistABCSHA512 = "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f"
	nistABCSHA1   = "a9993e364706816aba3e25717850c26c9cd0d89d"
	rfc1321ABCMD5 = "900150983cd24fb0d6963f7d28e17f72"
)

// k8Case is one digest family: how Go reaches its description, the Swift
// expression that prints the same description, and the published hex the
// description must carry.
type k8Case struct {
	name  string
	swift string
	hex   string
	desc  func(t *testing.T, h *Handle) string
}

func k8Cases() []k8Case {
	return []k8Case{
		{
			name:  "SHA256Digest.description",
			swift: `SHA256.hash(data: Array("abc".utf8)).description`,
			hex:   nistABC,
			desc: func(t *testing.T, h *Handle) string {
				s, err := h.NewSHA256()
				if err != nil {
					t.Fatalf("NewSHA256: %v", err)
				}
				defer s.Close()
				if err := s.Update([]byte("abc")); err != nil {
					t.Fatalf("Update: %v", err)
				}
				d, err := s.Finalize()
				if err != nil {
					t.Fatalf("Finalize: %v", err)
				}
				defer d.Close()
				text, err := d.Description()
				if err != nil {
					t.Fatalf("SHA256Digest.Description: %v", err)
				}
				return text
			},
		},
		{
			name:  "SHA384Digest.description",
			swift: `SHA384.hash(data: Array("abc".utf8)).description`,
			hex:   nistABCSHA384,
			desc: func(t *testing.T, h *Handle) string {
				s, err := h.NewSHA384()
				if err != nil {
					t.Fatalf("NewSHA384: %v", err)
				}
				defer s.Close()
				if err := s.Update([]byte("abc")); err != nil {
					t.Fatalf("Update: %v", err)
				}
				d, err := s.Finalize()
				if err != nil {
					t.Fatalf("Finalize: %v", err)
				}
				defer d.Close()
				text, err := d.Description()
				if err != nil {
					t.Fatalf("SHA384Digest.Description: %v", err)
				}
				return text
			},
		},
		{
			name:  "SHA512Digest.description",
			swift: `SHA512.hash(data: Array("abc".utf8)).description`,
			hex:   nistABCSHA512,
			desc: func(t *testing.T, h *Handle) string {
				s, err := h.NewSHA512()
				if err != nil {
					t.Fatalf("NewSHA512: %v", err)
				}
				defer s.Close()
				if err := s.Update([]byte("abc")); err != nil {
					t.Fatalf("Update: %v", err)
				}
				d, err := s.Finalize()
				if err != nil {
					t.Fatalf("Finalize: %v", err)
				}
				defer d.Close()
				text, err := d.Description()
				if err != nil {
					t.Fatalf("SHA512Digest.Description: %v", err)
				}
				return text
			},
		},
		{
			name:  "Insecure.SHA1Digest.description",
			swift: `Insecure.SHA1.hash(data: Array("abc".utf8)).description`,
			hex:   nistABCSHA1,
			desc: func(t *testing.T, h *Handle) string {
				s, err := h.NewInsecureSHA1()
				if err != nil {
					t.Fatalf("NewInsecureSHA1: %v", err)
				}
				defer s.Close()
				if err := s.Update([]byte("abc")); err != nil {
					t.Fatalf("Update: %v", err)
				}
				d, err := s.Finalize()
				if err != nil {
					t.Fatalf("Finalize: %v", err)
				}
				defer d.Close()
				text, err := d.Description()
				if err != nil {
					t.Fatalf("InsecureSHA1Digest.Description: %v", err)
				}
				return text
			},
		},
		{
			name:  "Insecure.MD5Digest.description",
			swift: `Insecure.MD5.hash(data: Array("abc".utf8)).description`,
			hex:   rfc1321ABCMD5,
			desc: func(t *testing.T, h *Handle) string {
				s, err := h.NewInsecureMD5()
				if err != nil {
					t.Fatalf("NewInsecureMD5: %v", err)
				}
				defer s.Close()
				if err := s.Update([]byte("abc")); err != nil {
					t.Fatalf("Update: %v", err)
				}
				d, err := s.Finalize()
				if err != nil {
					t.Fatalf("Finalize: %v", err)
				}
				defer d.Close()
				text, err := d.Description()
				if err != nil {
					t.Fatalf("InsecureMD5Digest.Description: %v", err)
				}
				return text
			},
		},
	}
}

// TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector is the gate.
//
// The description is read by the GENERATED getter from storage Go allocated
// for the digest. It is compared, per family, against a Swift program
// compiled and run on this host, and required to contain the published hex of
// the same digest, so that a getter answering some other String — the
// receiver's debugDescription, a sibling type's description, an empty String
// — is a wrong answer against two independent expectations.
func TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	cases := k8Cases()
	exprs := make([]string, len(cases))
	for i, c := range cases {
		exprs[i] = c.swift
	}
	oracle := k1SwiftOracle(t, exprs)

	for i, c := range cases {
		got := c.desc(t, h)
		t.Logf("%-34s Go+CryptoKit %q", c.name, got)
		t.Logf("%-34s Swift        %q", "", oracle[i])
		if got != oracle[i] {
			t.Errorf("%s: Go+CryptoKit = %q, Swift on this host = %q", c.name, got, oracle[i])
		}
		if !strings.Contains(got, c.hex) {
			t.Errorf("%s: Go+CryptoKit = %q does not carry the published digest %s", c.name, got, c.hex)
		}
	}
}

// TestK8DescriptionReadsTwiceFromTheSameValue asserts the getter borrows the
// value rather than consuming it: a second read of the same digest answers
// the same String, and the digest's own storage is untouched, which is what a
// caller of a getter on a value it still holds is owed.
func TestK8DescriptionReadsTwiceFromTheSameValue(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	s, err := h.NewSHA256()
	if err != nil {
		t.Fatalf("NewSHA256: %v", err)
	}
	defer s.Close()
	if err := s.Update([]byte("abc")); err != nil {
		t.Fatalf("Update: %v", err)
	}
	d, err := s.Finalize()
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	defer d.Close()
	before, err := d.StorageBytes()
	if err != nil {
		t.Fatalf("StorageBytes: %v", err)
	}
	first, err := d.Description()
	if err != nil {
		t.Fatalf("Description: %v", err)
	}
	second, err := d.Description()
	if err != nil {
		t.Fatalf("Description, second read: %v", err)
	}
	after, err := d.StorageBytes()
	if err != nil {
		t.Fatalf("StorageBytes, after: %v", err)
	}
	if first != second {
		t.Errorf("two reads of one digest's description differ: %q then %q", first, second)
	}
	if string(before) != string(after) {
		t.Errorf("reading description changed the digest's storage: % x -> % x", before, after)
	}
	t.Logf("SHA256Digest.Description read twice: %q", first)
}

// TestK8NothingMaySkipOnAHostThatHasCryptoKit keeps K1's rule true for what K8
// added: on a host whose CryptoKit opens, the K8 gate must run, so its
// preconditions are asserted here as failures rather than left as skips.
func TestK8NothingMaySkipOnAHostThatHasCryptoKit(t *testing.T) {
	present, why := cryptoKitPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: dlopen(%s) failed: %v", cryptoKitFramework, why)
	}
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed on a host that has CryptoKit, so the K8 oracle would be unavailable: %v", err)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("CryptoKit is present and the generated package did not open against it: %v", err)
	}
	defer h.Close()
}

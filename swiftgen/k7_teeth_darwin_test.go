//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK7NestedPrivateKeyMutationTeeth proves the same-value Go/Swift oracle
// observes both halves of the new path. The null control runs first; skipping
// either the initializer or the getter must then fail by a K7 assertion.
func TestK7NestedPrivateKeyMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			name: "P256 Signing initializer is not called",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK7NestedPrivateKeysAgreeWithGoAndSwift",
			old: `	_, err = planNewP256SigningPrivateKeyWithCompactRepresentable.Execute(lib.symNewP256SigningPrivateKeyWithCompactRepresentable, meta.R1, uintptr(value.Pointer()), args)
	if err != nil {
		value.Discard()
		return nil, err
	}
	value.SetInitialized()
	return &P256SigningPrivateKey{lib: lib, gen: lib.gen, value: value}, nil`,
			new: `	_ = args
	value.Discard()
	return nil, fmt.Errorf("mutation: P256 Signing initializer was skipped")`,
		},
		{
			name: "P256 Signing PEM getter is not called",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK7NestedPrivateKeysAgreeWithGoAndSwift",
			old: `	result, err := planP256SigningPrivateKeyPemRepresentationGetter.Execute(v.lib.symP256SigningPrivateKeyPemRepresentationGetter, uintptr(v.value.Pointer()), 0, nil)
	runtime.KeepAlive(v)
	if err != nil {
		return "", err
	}
	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", err
	}
	if err := ret.Release(); err != nil {
		return "", err
	}
	return text, nil`,
			new: `	runtime.KeepAlive(v)
	return "", nil`,
		},
	})
}

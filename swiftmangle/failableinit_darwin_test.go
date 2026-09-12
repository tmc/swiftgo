//go:build darwin

package swiftmangle

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

const foundationImage = "/System/Library/Frameworks/Foundation.framework/Foundation"

// TestFailableInitializerOptionalTakesAnEntityIndex pins the failable
// initializer's result spelling on the one signature that can tell the two
// spellings apart: an initializer whose parameter type is the same Optional as
// its result.
//
// The result of init? is Optional<Nominal>, and it takes an entity index of
// its own. Writing it as the nominal's back-reference followed by a raw Sg
// leaves the Optional out of the substitution table, so a later parameter of
// the same type is spelled out again — ACSgh where the compiler writes AFh.
//
// The want column is swiftc's, read off -emit-sil for a file that calls each
// initializer:
//
//	import Foundation
//	public func e(_ p: String, _ b: URL?) -> URL? { URL(string: p, relativeTo: b) }
//	  swiftc -O -emit-sil probe.swift
//
// It is written out rather than scraped so that each row names a specific
// declaration, and dlsym against the shipped Foundation then keeps the literal
// from drifting away from the image.
func TestFailableInitializerOptionalTakesAnEntityIndex(t *testing.T) {
	urlKinds := map[string]Nominal{"Foundation.URL": Struct}
	tests := []struct {
		name     string
		labels   []string
		params   []string
		failable bool
		want     string
	}{
		// The two rows whose result Optional is never mentioned
		// again. These are the already-bound failable initializers,
		// and the raw atom spelled them the same way.
		{"string", []string{"string"}, []string{"__shared Swift.String"}, true,
			"$s10Foundation3URLV6stringACSgSSh_tcfC"},
		{"string_encodingInvalidCharacters", []string{"string", "encodingInvalidCharacters"},
			[]string{"__shared Swift.String", "Swift.Bool"}, true,
			"$s10Foundation3URLV6string25encodingInvalidCharactersACSgSSh_SbtcfC"},

		// The row that separates the two spellings: URL? is both the
		// result's payload and the second parameter, so the parameter
		// is AF, the Optional's own back-reference.
		{"string_relativeTo", []string{"string", "relativeTo"},
			[]string{"__shared Swift.String", "__shared Foundation.URL?"}, true,
			"$s10Foundation3URLV6string10relativeToACSgSSh_AFhtcfC"},

		// The non-failable siblings, for the contrast: with no
		// Optional result there is nothing for the parameter to
		// back-reference, so URL? is written out as ACSg.
		{"fileURLWithPath_relativeTo", []string{"fileURLWithPath", "relativeTo"},
			[]string{"__shared Swift.String", "__shared Foundation.URL?"}, false,
			"$s10Foundation3URLV15fileURLWithPath10relativeToACSSh_ACSghtcfC"},
		{"fileURLWithPath_isDirectory_relativeTo", []string{"fileURLWithPath", "isDirectory", "relativeTo"},
			[]string{"__shared Swift.String", "Swift.Bool", "__shared Foundation.URL?"}, false,
			"$s10Foundation3URLV15fileURLWithPath11isDirectory10relativeToACSSh_SbACSghtcfC"},
	}

	// No os.Stat first: on a host whose system frameworks live only in the
	// dyld shared cache the path does not exist as a file and dlopen still
	// resolves it.
	h, err := dl.Dlopen(foundationImage, dl.RTLD_LAZY)
	if err != nil {
		fixture.Foreign(t, "Foundation did not open on this host: %v", err)
	}
	defer dl.Dlclose(h)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleInitializer(Init{
				Module: "Foundation", Nominal: "URL", NominalKind: Struct,
				Labels: tt.labels, Params: tt.params,
				Failable: tt.failable, TypeKinds: urlKinds,
			})
			if err != nil {
				t.Fatalf("MangleInitializer: %v", err)
			}
			if got != tt.want {
				t.Errorf("MangleInitializer = %s, want %s", got, tt.want)
			}
			if _, err := dl.Dlsym(h, got); err != nil {
				t.Errorf("%s: want resolved in Foundation, got %v", got, err)
			}
		})
	}

	// The calibration arm. This is what the raw-Sg form produced for the
	// string_relativeTo row, and it resolves to nothing: the spelling was
	// not merely unconventional, it named no entry point.
	t.Run("raw_Sg_spelling_resolves_to_nothing", func(t *testing.T) {
		const stale = "$s10Foundation3URLV6string10relativeToACSgSSh_ACSghtcfC"
		if _, err := dl.Dlsym(h, stale); err == nil {
			t.Errorf("%s: resolved, want missing", stale)
		}
	})
}

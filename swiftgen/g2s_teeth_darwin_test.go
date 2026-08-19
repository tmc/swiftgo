//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestG2SymbolScopeMutationTeeth is the teeth for the symbols half of G2's
// contract: two handles do not share symbols.
//
// The values half has had teeth since G2h. This half could not be given any
// until there were two images exporting one name, because with a single image
// in the process a scoped resolution and a global one MUST agree and the
// agreement discriminates nothing. The audit that found this control ungated
// first claimed the contract was false; the two-image measurement refuted that
// and left it true and merely untested, which is what these mutations fix.
func TestG2SymbolScopeMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftcall/", []treeMutation{
		{
			// THE ROADMAP'S NAMED MUTATION at :194, "resolve a
			// symbol globally".
			//
			// It is not a wild rewrite: RTLD_GLOBAL is already what
			// Open passes, so every one of these symbols really is
			// in the global namespace and a global resolution
			// succeeds. It returns the FIRST-LOADED definition to
			// both handles, so the two handles agree on an address
			// that belongs to one of them.
			//
			// Nothing crashes and nothing returns nonsense: the
			// mutated code answers 111 twice, which is a correct
			// value from the wrong image. A gate that compared
			// results without a second body could not see it.
			name: "a handle's symbol resolved through the global namespace",
			file: "swiftcall/image.go",
			gate: "TestG2TwoImagesResolveIndependently",
			old:  "\taddr, err := dl.Dlsym(im.handle, name)",
			new:  "\taddr, err := dl.Dlsym(dl.RTLD_DEFAULT, name)",
		},
		{
			// The loader flag itself, which the audit suspected of
			// making the contract untrue and which the measurement
			// cleared. RTLD_LOCAL keeps the symbols out of the
			// global namespace, so per-handle resolution is
			// unaffected and only the leak gate moves.
			//
			// It is here to hold the two facts apart. Sharing and
			// leaking are separate claims about the same flag, and
			// a single tooth over both would let either one stand
			// for the other.
			name: "the image opened without publishing its symbols globally",
			file: "swiftcall/image.go",
			gate: "TestG2GlobalResolutionIsFirstLoaded",
			old:  "\th, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)",
			new:  "\th, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_LOCAL)",
		},
	})
}

//go:build darwin

package machoexport

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
)

func TestReadExportsWithReexports(t *testing.T) {
	const foundationPath = "/System/Library/Frameworks/Foundation.framework/Foundation"
	if _, err := dl.Dlopen(foundationPath, dl.RTLD_LAZY|dl.RTLD_LOCAL); err != nil {
		t.Fatalf("dlopen Foundation: %v", err)
	}
	img, err := FindImage(foundationPath)
	if err != nil {
		t.Fatalf("FindImage(Foundation): %v", err)
	}
	reexports, err := img.Reexports()
	if err != nil {
		t.Fatalf("Reexports: %v", err)
	}
	if len(reexports) == 0 {
		t.Fatal("Foundation.Reexports() returned empty slice, expected sub-framework re-exports")
	}
	var sawSub bool
	for _, rp := range reexports {
		if strings.Contains(rp, "FoundationEssentials") || strings.Contains(rp, "CoreFoundation") {
			sawSub = true
			break
		}
	}
	if !sawSub {
		t.Fatalf("Foundation.Reexports() = %v, expected FoundationEssentials or CoreFoundation", reexports)
	}

	direct, err := img.ReadExports("_$s10Foundation")
	if err != nil {
		t.Fatalf("ReadExports: %v", err)
	}
	withRe, err := img.ReadExportsWithReexports("_$s10Foundation")
	if err != nil {
		t.Fatalf("ReadExportsWithReexports: %v", err)
	}
	if len(withRe) < len(direct) {
		t.Fatalf("ReadExportsWithReexports returned %d exports < direct %d", len(withRe), len(direct))
	}
	if len(withRe) == 0 {
		t.Fatal("ReadExportsWithReexports(_$s10Foundation) returned 0 exports")
	}
}

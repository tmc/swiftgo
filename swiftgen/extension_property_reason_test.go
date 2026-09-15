package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// TestExtensionPropertyRefusalNamesItsOwnBlocker holds the split in the
// extension arm of [Generator.propertyBindingRefusal].
//
// One reason used to cover the whole arm: "the accessor mangler carries one
// module". It is a fact about a foreign or retargeted extension, and the arm
// also refuses a local extension of a local type, where the accessor mangler
// carries the one module it needs and the member is refused for an entirely
// different reason — only a get-only description or debugDescription String
// getter has a measured lowering there. Measured SDK-wide at the commit that
// split this: of the 101 extension properties that reach this arm through a
// receiver group, 36 are the foreign or retargeted shape the old sentence
// described and 65 are local extensions it did not, and 47 of those 65 have
// an accessor symbol the mangler names and dlsym resolves. What refuses them
// is the shape this arm admits, not the module the mangler carries.
func TestExtensionPropertyRefusalNamesItsOwnBlocker(t *testing.T) {
	property := func(name, result string, accessors ...string) swiftinterface.Decl {
		return swiftinterface.Decl{
			Kind: swiftinterface.KindVar, Name: name, Results: []string{result},
			Accessors: accessors, Scope: swiftinterface.ScopeExtension,
			ParentType: "Widget", ExtensionNominal: "Widget",
			ExtensionModule: "Test", ExtensionResolved: true,
		}
	}
	unresolved := property("description", "Swift.String", "get")
	unresolved.ExtensionResolved = false
	foreign := property("description", "Swift.String", "get")
	foreign.ExtensionModule = "Other"
	retargeted := property("description", "Swift.String", "get")
	retargeted.ExtensionManglingModule = "Other"

	tests := []struct {
		name string
		decl swiftinterface.Decl
		want string
	}{
		{"local get-only description binds", property("description", "Swift.String", "get"), ""},
		{"local get-only debugDescription binds", property("debugDescription", "Swift.String", "get"), ""},
		{"unresolved extension", unresolved, extensionModuleUnread},
		{"foreign extended type", foreign, extensionTwoModules},
		{"retargeted extension", retargeted, extensionTwoModules},
		{"local other name", property("rank", "Swift.String", "get"), extensionUnmeasuredShape},
		{"local non-String result", property("description", "Swift.Int", "get"), extensionUnmeasuredShape},
		{"local settable", property("description", "Swift.String", "get", "set"), extensionUnmeasuredShape},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "Test", Probe: func(string) error { return nil }}
			d := tt.decl
			if _, why := g.propertyBindingRefusal(&d, swiftmangle.Struct, false); why != tt.want {
				t.Errorf("reason = %q, want %q", why, tt.want)
			}
		})
	}
}

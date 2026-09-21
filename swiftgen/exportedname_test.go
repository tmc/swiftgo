package swiftgen

import "testing"

// TestExportedNameEmpty pins the empty case. exportedName is called on
// receiverGoType's answer while disambiguating colliding constructor names
// (receiverConstructorGoNames), and receiverGoType answers "" for any type it
// does not lower -- so an admitted-but-unlowered parameter shape reaches here.
// Without the guard this panics with index out of range rather than failing.
func TestExportedNameEmpty(t *testing.T) {
	if got := exportedName(""); got != "" {
		t.Errorf("exportedName(%q) = %q, want %q", "", got, "")
	}
	if got := exportedName("url"); got != "Url" {
		t.Errorf("exportedName(%q) = %q, want %q", "url", got, "Url")
	}
}

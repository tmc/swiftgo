//go:build darwin

package swiftcall

import (
	"strings"
	"testing"
)

// TestRequireMacOSComparesBothDirections is the gate over G2's version half.
//
// Both directions are required, and the second one is the one that keeps the
// check honest: a RequireMacOS that returned an error for everything would
// satisfy "a host below the minimum is refused" and would break every
// generated package on every host. So the gate says what must open as loudly
// as it says what must not.
func TestRequireMacOSComparesBothDirections(t *testing.T) {
	host, err := HostMacOS()
	if err != nil {
		t.Fatalf("the host cannot name its own macOS version: %v", err)
	}
	if _, err := parseMacOSVersion(host); err != nil {
		t.Fatalf("kern.osproductversion reads %q, which this parser cannot read: %v", host, err)
	}
	t.Logf("host macOS %s", host)

	tests := []struct {
		name    string
		minimum string
		host    string
		wantErr string // "" means the pair must be accepted
	}{
		{name: "the host is newer than the minimum", minimum: "15.0", host: "26.6.1"},
		{name: "the host is the minimum exactly", minimum: "26.6.1", host: "26.6.1"},
		{name: "the minimum omits components the host carries", minimum: "26", host: "26.6.1"},
		{name: "the host is one patch below", minimum: "26.6.2", host: "26.6.1", wantErr: "generated for macOS 26.6.2 and the host is macOS 26.6.1"},
		{name: "the host is one minor below", minimum: "26.7", host: "26.6.1", wantErr: "generated for macOS 26.7 and the host is macOS 26.6.1"},
		{name: "the host is a whole release below", minimum: "26.0", host: "15.4", wantErr: "generated for macOS 26.0 and the host is macOS 15.4"},
		{name: "no recorded minimum is refused, not waved through", minimum: "", host: "26.6.1", wantErr: "records no minimum macOS"},
		{name: "an unreadable minimum is refused", minimum: "26.x", host: "26.6.1", wantErr: `minimum macOS "26.x"`},
		{name: "an unreadable host version is refused", minimum: "26.0", host: "sequoia", wantErr: `host macOS "sequoia"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := requireMacOSAgainst(tt.minimum, tt.host)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("minimum %q on host %q was refused: %v", tt.minimum, tt.host, err)
			case tt.wantErr == "":
				return
			case err == nil:
				t.Fatalf("minimum %q on host %q was accepted; want an error naming %q", tt.minimum, tt.host, tt.wantErr)
			case !strings.Contains(err.Error(), tt.wantErr):
				t.Fatalf("minimum %q on host %q: error %q does not name %q", tt.minimum, tt.host, err, tt.wantErr)
			}
		})
	}

	// The same two directions against the REAL host, so the gate cannot pass
	// on a table alone while RequireMacOS reads something else.
	if err := RequireMacOS("10.0"); err != nil {
		t.Errorf("a package generated for macOS 10.0 was refused on this host: %v", err)
	}
	if err := RequireMacOS("99.0"); err == nil {
		t.Error("a package generated for macOS 99.0 opened on this host, so nothing was compared")
	} else if !strings.Contains(err.Error(), host) {
		t.Errorf("the refusal %q does not name the host version %s it refused", err, host)
	}
}

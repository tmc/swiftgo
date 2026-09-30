package swiftgen

import (
	"bytes"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestURLDataRepresentationParam pins the one Data parameter the receiver
// path admits. The two-word convention was measured for the first parameter
// of URL.init?(dataRepresentation:relativeTo:isAbsolute:), borrowed; every
// neighbour of that shape is refused rather than assumed to share it.
func TestURLDataRepresentationParam(t *testing.T) {
	data := swiftinterface.Param{Label: "dataRepresentation", Type: "Foundation.Data", Ownership: "__shared"}
	with := func(f func(*swiftinterface.Param)) swiftinterface.Param {
		p := data
		f(&p)
		return p
	}
	tests := []struct {
		name    string
		module  string
		nominal string
		i       int
		p       swiftinterface.Param
		noData  bool
		want    string
	}{
		{"measured", "Foundation", "URL", 0, data, false, "*Data"},
		{"no Data wrapper", "Foundation", "URL", 0, data, true, ""},
		{"other module", "FoundationEssentials", "URL", 0, data, false, ""},
		{"other nominal", "Foundation", "URLComponents", 0, data, false, ""},
		{"method path", "Foundation", "", 0, data, false, ""},
		{"second position", "Foundation", "URL", 1, data, false, ""},
		{"other label", "Foundation", "URL", 0, with(func(p *swiftinterface.Param) { p.Label = "bookmarkData" }), false, ""},
		{"owned", "Foundation", "URL", 0, with(func(p *swiftinterface.Param) { p.Ownership = "__owned" }), false, ""},
		{"bare", "Foundation", "URL", 0, with(func(p *swiftinterface.Param) { p.Ownership = "" }), false, ""},
		{"inout", "Foundation", "URL", 0, with(func(p *swiftinterface.Param) { p.InOut = true }), false, ""},
		{"optional", "Foundation", "URL", 0, with(func(p *swiftinterface.Param) { p.Type = "Foundation.Data?" }), false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &Generator{Module: tt.module, dataBindingDone: true}
			if !tt.noData {
				g.dataBinding = &ReceiverBinding{TypeName: "Data", GoName: "Data"}
			}
			got, ok := g.urlDataRepresentationParam(tt.nominal, tt.i, tt.p)
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("urlDataRepresentationParam(%q, %d, %+v) = %q, %v; want %q", tt.nominal, tt.i, tt.p, got, ok, tt.want)
			}
		})
	}
}

// A generator admitting init?(dataRepresentation:) without URL(string:)
// cannot build the rows' Data argument; it must say so, not panic.
func TestEmitURLDataSampleNeedsStringInit(t *testing.T) {
	var b bytes.Buffer
	err := emitURLDataSample(&b, ReceiverBinding{TypeName: "URL"})
	if err == nil {
		t.Fatalf("emitURLDataSample with no URL(string:) = nil error; wrote %q", b.String())
	}
}

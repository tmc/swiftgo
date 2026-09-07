package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"strings"
	"testing"
)

func TestReceiverInitializerPlans(t *testing.T) {
	f, err := swiftinterface.Parse(strings.NewReader(`// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name m
public struct Multiple {
 public init(count: Swift.Int)
 public init(scale: Swift.Int)
 public var value: Swift.Int { get }
}
`), "m")
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Decls {
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	g := Generator{Module: "m", Library: "unused", Header: f.Header, Decls: f.Decls, MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	plans := make(map[string]int)
	for _, plan := range res.Plans {
		plans[plan.Symbol]++
	}
	multiple := 0
	for _, receiver := range res.Receivers {
		if len(receiver.Initializers) > 1 {
			multiple++
		}
		for _, in := range receiver.initializers() {
			if plans[in.Symbol] != 1 {
				t.Errorf("%s: serialized %d plans for %s, want one", in.GoName, plans[in.Symbol], in.Symbol)
			}
		}
	}
	if multiple == 0 {
		t.Fatal("no receiver with multiple initializers was exercised")
	}
}

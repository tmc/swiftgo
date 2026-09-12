package swiftinterface

import "testing"

func TestDescriptionExtensionResolution(t *testing.T) {
	for _, tt := range []struct {
		name, target, member string
		want                 bool
	}{
		{"description", "F.Value : Swift.CustomStringConvertible", "public var description: Swift.String { get }", true},
		{"debug", "F.Value : Swift.CustomDebugStringConvertible", "public var debugDescription: Swift.String { get }", true},
		{"setter", "F.Value : Swift.CustomStringConvertible", "public var description: Swift.String { get set }", false},
		{"optional", "F.Value : Swift.CustomStringConvertible", "public var description: Swift.String? { get }", false},
		{"mirror", "F.Value : Swift.CustomReflectable", "public var customMirror: Swift.Mirror { get }", false},
		{"static", "F.Value : Swift.CustomStringConvertible", "public static var description: Swift.String { get }", false},
		{"method", "F.Value : Swift.CustomStringConvertible", "public func description() -> Swift.String", false},
		{"foreign", "Other.Value : Swift.CustomStringConvertible", "public var description: Swift.String { get }", false},
		{"where", "F.Value : Swift.CustomStringConvertible where T : Swift.Hashable", "public var description: Swift.String { get }", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ds := parseOne(t, "F", "public struct Value {\n public init()\n}\nextension "+tt.target+" {\n "+tt.member+"\n}\n")
			for _, d := range ds {
				if d.Scope == ScopeExtension {
					if d.ExtensionResolved != tt.want {
						t.Fatalf("resolved=%t, want %t: %s", d.ExtensionResolved, tt.want, d.ExtensionResolutionWhy)
					}
					return
				}
			}
			t.Fatal("missing extension member")
		})
	}
}

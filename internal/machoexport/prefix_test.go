package machoexport

import "testing"

func TestSwiftSymbolPrefix(t *testing.T) {
	tests := []struct {
		name   string
		want   string
		wantOK bool
	}{
		{"MyModule.add(_:_:)", "_$s8MyModule3add", true},
		{"MyModule.add(Swift.Int, Swift.Int) -> Swift.Int", "_$s8MyModule3add", true},
		{"Foundation.URL", "_$s10Foundation3URL", true},
		{"Foundation.URL.init(string:)", "_$s10Foundation3URL", true},
		{"SwiftUI.Text.accessibilityLabel(_:)", "_$s7SwiftUI4Text", true},
		{"MyModule.", "_$s8MyModule", true},
		{"add(_:_:)", "", false},
		{"Swift.Int", "", false},
		{"__C.CGRect", "", false},
		{"", "", false},
		{".leadingDot", "", false},
		{"MyModule.+(_:_:)", "_$s8MyModule", true},
	}
	for _, tc := range tests {
		got, ok := SwiftSymbolPrefix(tc.name)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("SwiftSymbolPrefix(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.wantOK)
		}
	}
}

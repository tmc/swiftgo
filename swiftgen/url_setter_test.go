package swiftgen

import "testing"

func TestURLSetterAdmission(t *testing.T) {
	for _, tt := range []struct {
		module, nominal, typ string
		want                 bool
	}{
		{"Foundation", "URLComponents", "string", true},
		{"Foundation", "URLComponents", "OptionalString", true},
		{"Foundation", "URLComponents", "OptionalInt", true},
		{"Foundation", "URLResourceValues", "OptionalString", true},
		{"Foundation", "URLResourceValues", "OptionalInt", true},
		{"Other", "URLComponents", "string", false},
		{"Foundation", "Other", "string", false},
		{"Foundation", "URL", "string", false},
		{"Foundation", "URLComponents", "OptionalInt64", false},
		{"Foundation", "URLComponents", "OptionalFloat64", false},
		{"Foundation", "URLComponents", "[]string", false},
	} {
		t.Run(tt.module+"."+tt.nominal+"."+tt.typ, func(t *testing.T) {
			if got := urlSetter(tt.module, tt.nominal, tt.typ); got != tt.want {
				t.Fatalf("urlSetter=%v, want %v", got, tt.want)
			}
		})
	}
}

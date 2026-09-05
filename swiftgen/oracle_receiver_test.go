package swiftgen

import "testing"

func TestSwiftReceiverFactory(t *testing.T) {
	for _, tt := range []struct {
		name     string
		receiver ReceiverBinding
		factory  string
		want     string
		invalid  bool
	}{
		{"default", ReceiverBinding{TypeName: "Effect"}, "", "Effect()", false},
		{"factory", ReceiverBinding{TypeName: "Effect"}, "Effect.default", "(Effect.default)", false},
		{"arguments", ReceiverBinding{TypeName: "Effect", InitParams: []string{"Swift.Int"}}, "Effect.default", "", true},
		{"throwing", ReceiverBinding{TypeName: "Effect", InitThrows: true}, "Effect.default", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "Test"}
			if tt.factory != "" {
				g.SwiftReceiverFactories = map[string]string{"Effect": tt.factory}
			}
			err := g.validateSwiftReceiverFactories([]ReceiverBinding{tt.receiver})
			if (err != nil) != tt.invalid {
				t.Fatalf("validation = %v", err)
			}
			if tt.invalid {
				return
			}
			if got := g.receiverSwiftExpr(tt.receiver, ""); got != tt.want {
				t.Fatalf("expression = %q, want %q", got, tt.want)
			}
		})
	}
	for _, factory := range []string{"", "Effect.default"} {
		g := Generator{Module: "Test", SwiftReceiverFactories: map[string]string{"Unknown": factory}}
		if err := g.validateSwiftReceiverFactories(nil); err == nil {
			t.Fatal("unmatched factory accepted")
		}
	}
}

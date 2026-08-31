package swiftgen

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

func TestReceiverGroupFailuresNameEveryMember(t *testing.T) {
	member := func(kind swiftinterface.DeclKind, name string) *swiftinterface.Decl {
		return &swiftinterface.Decl{
			Module: "m", Kind: kind, Name: name, ParentType: "S",
			ParentKind: swiftinterface.KindStruct, Scope: swiftinterface.ScopeType,
			ScopeName: "S", Verdict: swiftinterface.VerdictDirect,
		}
	}
	group := func(initCount int) *receiverGroup {
		gr := &receiverGroup{name: "S", kind: swiftmangle.Struct, manglingModule: "m"}
		for range initCount {
			gr.inits = append(gr.inits, member(swiftinterface.KindInit, ""))
		}
		gr.methods = append(gr.methods, member(swiftinterface.KindFunc, "f"))
		return gr
	}

	tests := []struct {
		name  string
		group func() *receiverGroup
		gen   func() *Generator
		want  string
	}{
		{
			name:  "no initializer",
			group: func() *receiverGroup { return group(0) },
			gen:   func() *Generator { return &Generator{Module: "m"} },
			want:  "receiver group has no usable initializer",
		},
		{
			name:  "multiple initializers",
			group: func() *receiverGroup { return group(2) },
			gen:   func() *Generator { return &Generator{Module: "m"} },
			want:  "receiver group has multiple usable initializers",
		},
		{
			name: "unsupported initializer parameter",
			group: func() *receiverGroup {
				gr := group(1)
				gr.inits[0].Params = []swiftinterface.Param{{Type: "Swift.Hasher"}}
				return gr
			},
			gen:  func() *Generator { return &Generator{Module: "m"} },
			want: "receiver initializer parameters are unsupported",
		},
		{
			name: "unread parent mangling module",
			group: func() *receiverGroup {
				gr := group(1)
				gr.manglingModule = ""
				return gr
			},
			gen:  func() *Generator { return &Generator{Module: "m"} },
			want: "receiver parent mangling module is unresolved",
		},
		{
			name:  "unresolved metadata",
			group: func() *receiverGroup { return group(1) },
			gen: func() *Generator {
				return &Generator{Module: "m", Probe: func(string) error { return errors.New("missing") }}
			},
			want: "receiver metadata symbol is unresolved or unsupported",
		},
		{
			name: "unread initializer mangling module",
			group: func() *receiverGroup {
				gr := group(1)
				gr.inits[0].ManglingModuleUnread = true
				return gr
			},
			gen:  func() *Generator { return &Generator{Module: "m", Probe: resolveAll} },
			want: "receiver initializer mangling module is unresolved",
		},
		{
			name:  "unresolved initializer",
			group: func() *receiverGroup { return group(1) },
			gen: func() *Generator {
				calls := 0
				return &Generator{Module: "m", Probe: func(string) error {
					calls++
					if calls == 2 {
						return errors.New("missing")
					}
					return nil
				}}
			},
			want: "receiver initializer symbol is unresolved or unsupported",
		},
		{
			name: "no callable member",
			group: func() *receiverGroup {
				gr := group(1)
				gr.methods = nil
				return gr
			},
			gen:  func() *Generator { return &Generator{Module: "m", Probe: resolveAll} },
			want: "receiver group has no callable members",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gr := test.group()
			_, refused, ok := test.gen().buildReceiverBinding(gr)
			if ok {
				t.Fatal("buildReceiverBinding accepted a failed receiver group")
			}
			for _, members := range [][]*swiftinterface.Decl{gr.inits, gr.methods, gr.properties, gr.subscripts} {
				for _, d := range members {
					if got := refused[d]; got != test.want {
						t.Errorf("%s %q refusal = %q, want %q", d.Kind, d.Name, got, test.want)
					}
				}
			}
		})
	}
}

func TestReceiverGroupFailureReachesDeclarationRefusal(t *testing.T) {
	method := swiftinterface.Decl{
		Module: "m", Kind: swiftinterface.KindFunc, Name: "f", ParentType: "S",
		ParentKind: swiftinterface.KindStruct, Scope: swiftinterface.ScopeType,
		ScopeName: "S", Verdict: swiftinterface.VerdictDirect,
	}
	g := Generator{
		Module: "m", Library: "libm.dylib", Header: testHeader("m"), MinimumMacOS: "26.0",
		Probe: resolveAll, skipSoleMetrics: true,
		Decls: []swiftinterface.Decl{
			{Module: "m", Kind: swiftinterface.KindStruct, Name: "S", Scope: swiftinterface.ScopeTopLevel},
			method,
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, refusal := range res.Refused {
		if refusal.Index == 1 {
			if got, want := refusal.Reason, "receiver group has no usable initializer"; got != want {
				t.Fatalf("method refusal = %q, want %q", got, want)
			}
			return
		}
	}
	t.Fatal("method was neither refused nor accepted")
}

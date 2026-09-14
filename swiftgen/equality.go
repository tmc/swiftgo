package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// equalityReceiver is the measured operator admission policy. The argument
// lowering is the existing resilient-struct shape, not a URL representation.
// Other Equatable conformers need their own convention and semantic witnesses.
func (g *Generator) equalityReceiver(d *swiftinterface.Decl, static *staticContext) *ReceiverBinding {
	if d.Kind != swiftinterface.KindFunc || !d.IsStatic || d.IsAsync || d.ParentFrozen || d.ParentGeneric || d.Verdict != swiftinterface.VerdictMetatypeSelf {
		return nil
	}
	if static == nil || static.module != "Foundation" || static.nominalModule != "Foundation" || (static.nominal != "URL" && static.nominal != "URLComponents" && static.nominal != "URLQueryItem" && static.nominal != "URL.Template.VariableName") || static.kind != swiftmangle.Struct || d.Name != "==" || d.IsThrows || len(d.Params) != 2 || len(d.Results) != 1 || d.Results[0] != "Swift.Bool" {
		return nil
	}
	for _, p := range d.Params {
		if p.Type != "Foundation."+static.nominal || p.InOut || paramOwnershipReason(0, p) != "" {
			return nil
		}
	}
	receivers, _ := g.receiverBindings()
	for _, r := range receivers {
		if r.TypeName == static.nominal && !r.IsClass {
			return &r
		}
	}
	return nil
}

func (g *Generator) emitEqualityCase(b *bytes.Buffer, bind Binding, row int) {
	r := *bind.equalityReceiver
	other := row
	if row%2 != 0 {
		other = (row + 1) % g.receiverSampleRows(r)
	}
	lhs := g.receiverSwiftExpr(r, g.receiverSwiftArgs(r, row))
	rhs := g.receiverSwiftExpr(r, g.receiverSwiftArgs(r, other))
	expr := "(" + lhs + ") == (" + rhs + ")"
	if len(r.initializers()) > 0 && r.initializers()[0].Failable {
		expr = "{ () -> String in guard let a = " + lhs + ", let b = " + rhs + " else { return \"nil operand\" }; return String(a == b) }()"
	}
	args := g.receiverPropertyGoArgs(r, row)
	if args != "" {
		args += ", " + g.receiverPropertyGoArgs(r, other)
	}
	fmt.Fprintf(b, "\t\t{Name: %q, Swift: %q, Go: func() string { return swiftVerify%s(%s) }},\n", bind.GoName+fmt.Sprintf("/%d", row), expr, bind.GoName, args)
}

func emitEqualityVerifyHelper(b *bytes.Buffer, bind Binding) {
	r := *bind.equalityReceiver
	var params []string
	for _, prefix := range []string{"a", "b"} {
		for i, typ := range r.InitParams {
			params = append(params, fmt.Sprintf("%s%d %s", prefix, i, typ))
		}
	}
	fmt.Fprintf(b, "func swiftVerify%s(%s) string {\n", bind.GoName, strings.Join(params, ", "))
	for _, prefix := range []string{"a", "b"} {
		var args []string
		for i := range r.InitParams {
			args = append(args, fmt.Sprintf("%s%d", prefix, i))
		}
		fmt.Fprintf(b, "\t%s, err := lib.%s(%s)\n\tif err != nil { panic(err) }\n", prefix, r.primaryConstructor(), strings.Join(args, ", "))
		emitCloseValueArgs(b, r, r.InitParams, prefix)
		fmt.Fprintf(b, "\tif %s != nil { defer %s.Close() }\n", prefix, prefix)
	}
	b.WriteString("\tif a == nil || b == nil { return \"nil operand\" }\n")
	fmt.Fprintf(b, "\tgot, err := lib.%s(a, b)\n\tif err != nil { panic(err) }\n\treturn fmt.Sprint(got)\n}\n\n", bind.GoName)
}

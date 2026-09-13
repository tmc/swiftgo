package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const importedStringRawBridge = "$sSS10FoundationE36_unconditionallyBridgeFromObjectiveCySSSo8NSStringCSgFZ"

// urlResourceNominalProperty admits only imported NSString-backed optional
// getters whose Objective-C typedef has a measured Swift metadata layout.
// These values are imported typed NSString aliases, so their raw values can
// use the same bridge as URLFileResourceType and URLFileProtection.
func (g *Generator) urlResourceNominalProperty(d *swiftinterface.Decl) (PropertyBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" ||
		d.Scope != swiftinterface.ScopeType || d.ParentType != "URLResourceValues" ||
		d.Kind != swiftinterface.KindVar || d.ParentKind != swiftinterface.KindStruct ||
		d.ParentFrozen || d.ParentGeneric || d.IsStatic || d.IsAsync || d.IsThrows || len(d.Results) != 1 ||
		len(d.Accessors) != 1 || d.Accessors[0] != "get" {
		return PropertyBinding{}, false
	}
	var spelling, mangled, symbol string
	switch d.Name {
	case "fileResourceType":
		spelling = "Foundation.URLFileResourceType?"
		mangled = "So21NSURLFileResourceTypea"
		symbol = "$s10Foundation17URLResourceValuesV16fileResourceTypeSo09NSURLFileeF0aSgvg"
	case "fileProtection":
		spelling = "Foundation.URLFileProtection?"
		mangled = "So23NSURLFileProtectionTypea"
		symbol = "$s10Foundation17URLResourceValuesV14fileProtectionSo09NSURLFileE4TypeaSgvg"
	case "ubiquitousItemDownloadingStatus":
		spelling = "Foundation.URLUbiquitousItemDownloadingStatus?"
		mangled = "So36NSURLUbiquitousItemDownloadingStatusa"
		symbol = "$s10Foundation17URLResourceValuesV31ubiquitousItemDownloadingStatusSo015NSURLUbiquitousefG0aSgvg"
	case "ubiquitousSharedItemCurrentUserRole":
		spelling = "Foundation.URLUbiquitousSharedItemRole?"
		mangled = "So29NSURLUbiquitousSharedItemRolea"
		symbol = "$s10Foundation17URLResourceValuesV35ubiquitousSharedItemCurrentUserRoleSo015NSURLUbiquitousefI0aSgvg"
	case "ubiquitousSharedItemCurrentUserPermissions":
		spelling = "Foundation.URLUbiquitousSharedItemPermissions?"
		mangled = "So36NSURLUbiquitousSharedItemPermissionsa"
		symbol = "$s10Foundation17URLResourceValuesV42ubiquitousSharedItemCurrentUserPermissionsSo015NSURLUbiquitousefI0aSgvg"
	default:
		return PropertyBinding{}, false
	}
	if d.Results[0] != spelling || g.Probe(symbol) != nil || g.Probe(importedStringRawBridge) != nil {
		return PropertyBinding{}, false
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return PropertyBinding{}, false
	}
	return PropertyBinding{
		Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
		Type: "OptionalString", SwiftType: spelling, Getter: symbol,
		IsComputed: true, ImportedRawType: mangled,
		GetterPlan: swiftcall.Plan{
			Symbol: symbol, Self: swiftcall.SelfPointer,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
	}, true
}

func emitImportedRawProperty(b *bytes.Buffer, receiver ReceiverBinding, property PropertyBinding, self string) {
	fmt.Fprintf(b, "// %s reads %s.%s?.rawValue as an optional Go string.\n", property.GoName, receiver.TypeName, property.Name)
	fmt.Fprintf(b, "func (v *%s) %s() (OptionalString, error) {\n", receiver.GoName, property.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return OptionalString{}, err }\n")
	fmt.Fprintf(b, "\ttyp, err := v.lib.runtime.TypeByMangledName(%q)\n", property.ImportedRawType)
	b.WriteString("\tif err != nil { return OptionalString{}, err }\n\tlayout := typ.Layout()\n\tif layout.Size != 8 || layout.Stride != 8 || layout.Alignment > 8 || layout.Trivial || layout.ExtraInhabitants == 0 { return OptionalString{}, fmt.Errorf(\"unmeasured imported string layout: %v\", layout) }\n")
	fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, nil)\n", planVar(receiver.GoName+property.GoName+"Getter"), symbolVar(receiver.GoName+property.GoName+"Getter"), self)
	b.WriteString("\truntime.KeepAlive(v)\n\tif err != nil { return OptionalString{}, err }\n\tword := result.R1\n\tif word == 0 { return OptionalString{}, nil }\n\tdefer typ.Destroy(unsafe.Pointer(&word))\n")
	fmt.Fprintf(b, "\tbridge := swiftcall.Plan{Symbol:%q, Args: []swiftcall.ArgSpec{{Kind:swiftcall.KindInt,Width:8,Align:8,Reg:0,Stack:-1}}, Result:swiftcall.ResultSpec{Kind:swiftcall.ResultInt,Reg:0,Count:2}}\n", importedStringRawBridge)
	fmt.Fprintf(b, "\ttext, err := bridge.Execute(v.lib.%s, 0, 0, []swiftcall.Arg{swiftcall.Int(word)})\n", symbolVar("ImportedStringRawBridge"))
	b.WriteString("\tif err != nil { return OptionalString{}, err }\n\ts := swiftstring.String{CountAndFlags:uint64(text.R1), Object:text.R2}\n\tdefer s.Release()\n\tvalue, err := s.GoString()\n\tif err != nil { return OptionalString{}, err }\n\treturn OptionalString{Value:value, Some:true}, nil\n}\n\n")
}

func packageUsesImportedRaw(res *Result) bool {
	for _, r := range res.Receivers {
		for _, p := range r.Properties {
			if p.ImportedRawType != "" {
				return true
			}
		}
	}
	for _, v := range res.OwnedValues {
		for _, p := range v.Properties {
			if p.ImportedRawType != "" {
				return true
			}
		}
	}
	return false
}

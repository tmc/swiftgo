// Package swiftgo provides Swift to Go source code translation.
//
// This package provides a rule-based translation engine for converting Swift code
// to Go. It is designed to be extensible, allowing users to add custom rules
// for domain-specific translations.
//
// Basic usage:
//
//	t := swiftgo.NewTranslator()
//	goCode := t.TranslateBody(swiftCode)
//
// With custom rules:
//
//	t := swiftgo.NewTranslator()
//	t.AddRule(&swiftgo.Rule{
//	    Name: "Custom rule",
//	    Match: func(line string) bool { ... },
//	    Translate: func(line string) string { ... },
//	})
//	goCode := t.TranslateBody(swiftCode)
package swiftgo

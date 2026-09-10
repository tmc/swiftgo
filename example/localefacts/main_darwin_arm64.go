// Localefacts prints the locale facts Foundation knows and Go does not.
//
// The Go standard library has no ICU: it can format a time, but it cannot
// say what a decimal separator, a currency symbol or a quotation mark is in
// the user's locale. Foundation can. This program asks it, through bindings
// swiftgen generated from Foundation.swiftinterface.
//
// Usage:
//
//	localefacts
//
// It prints the current locale's facts, one per line.
package main

import (
	"fmt"
	"os"

	"github.com/tmc/swiftgo/example/localefacts/internal/foundation"
)

const foundationPath = "/System/Library/Frameworks/Foundation.framework/Foundation"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "localefacts:", err)
		os.Exit(1)
	}
}

func run() error {
	lib, err := foundation.Open(foundationPath)
	if err != nil {
		return err
	}
	locale, err := lib.LocaleCurrent()
	if err != nil {
		return fmt.Errorf("current locale: %w", err)
	}
	defer locale.Close()

	id, err := locale.Identifier()
	if err != nil {
		return fmt.Errorf("identifier: %w", err)
	}
	fmt.Printf("%-20s %s\n", "identifier", id)

	metric, err := locale.UsesMetricSystem()
	if err != nil {
		return fmt.Errorf("uses metric system: %w", err)
	}
	fmt.Printf("%-20s %t\n", "metric system", metric)

	// Every remaining fact is optional in Foundation: a locale need not
	// name a currency or a collator. The binding reports that as Some,
	// so absent and empty stay distinguishable.
	facts := []struct {
		name string
		get  func() (foundation.OptionalString, error)
	}{
		{"language code", locale.LanguageCode},
		{"region code", locale.RegionCode},
		{"decimal separator", locale.DecimalSeparator},
		{"grouping separator", locale.GroupingSeparator},
		{"currency code", locale.CurrencyCode},
		{"currency symbol", locale.CurrencySymbol},
		{"quotation begin", locale.QuotationBeginDelimiter},
		{"quotation end", locale.QuotationEndDelimiter},
		{"collator identifier", locale.CollatorIdentifier},
	}
	for _, f := range facts {
		v, err := f.get()
		if err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
		if !v.Some {
			fmt.Printf("%-20s (none)\n", f.name)
			continue
		}
		fmt.Printf("%-20s %s\n", f.name, v.Value)
	}
	return nil
}

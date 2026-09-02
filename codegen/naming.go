// Package codegen provides utilities for generating Go code from Swift sources.
package codegen

import (
	"strings"
	"unicode"
)

// ToSnakeCase converts a string from CamelCase to snake_case.
// Examples:
//   ToSnakeCase("FooBar") -> "foo_bar"
//   ToSnakeCase("fooBar") -> "foo_bar"
//   ToSnakeCase("FooBarBaz") -> "foo_bar_baz"
//   ToSnakeCase("XMLParser") -> "xml_parser"
func ToSnakeCase(s string) string {
	if s == "" {
		return ""
	}

	var result strings.Builder
	result.Grow(len(s) + len(s)/2) // Estimate for underscores

	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			// Add underscore before uppercase letters (except at start)
			// But handle sequences of uppercase letters (like "XMLParser" -> "xml_parser")
			if i+1 < len(s) {
				next := rune(s[i+1])
				// If next char is lowercase, this starts a new word
				if unicode.IsLower(next) {
					result.WriteRune('_')
				} else {
					// Next is also uppercase - check if previous was lowercase
					prev := rune(s[i-1])
					if unicode.IsLower(prev) {
						result.WriteRune('_')
					}
				}
			} else {
				// Last character - check if previous was lowercase
				prev := rune(s[i-1])
				if unicode.IsLower(prev) {
					result.WriteRune('_')
				}
			}
		}
		result.WriteRune(unicode.ToLower(r))
	}

	return result.String()
}

// ToCamelCase converts a string from snake_case to camelCase.
// Examples:
//   ToCamelCase("foo_bar") -> "fooBar"
//   ToCamelCase("foo_bar_baz") -> "fooBarBaz"
//   ToCamelCase("FooBar") -> "fooBar"
func ToCamelCase(s string) string {
	if s == "" {
		return ""
	}

	parts := strings.Split(s, "_")
	if len(parts) == 1 {
		// No underscores - just lowercase first letter
		return strings.ToLower(parts[0][:1]) + parts[0][1:]
	}

	var result strings.Builder
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i == 0 {
			// First part stays lowercase
			result.WriteString(strings.ToLower(part))
		} else {
			// Subsequent parts get first letter capitalized
			result.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}

	return result.String()
}

// ToPascalCase converts a string from snake_case to PascalCase.
// Examples:
//   ToPascalCase("foo_bar") -> "FooBar"
//   ToPascalCase("foo_bar_baz") -> "FooBarBaz"
//   ToPascalCase("fooBar") -> "FooBar"
func ToPascalCase(s string) string {
	if s == "" {
		return ""
	}

	parts := strings.Split(s, "_")
	if len(parts) == 1 {
		// No underscores - just capitalize first letter
		return strings.ToUpper(parts[0][:1]) + parts[0][1:]
	}

	var result strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		// Capitalize first letter of each part
		result.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}

	return result.String()
}

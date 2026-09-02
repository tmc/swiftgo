package codegen

import "testing"

func TestToSnakeCase(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty string", "", ""},
		{"single word lowercase", "foo", "foo"},
		{"single word uppercase", "FOO", "foo"},
		{"camelCase", "fooBar", "foo_bar"},
		{"PascalCase", "FooBar", "foo_bar"},
		{"three words", "FooBarBaz", "foo_bar_baz"},
		{"acronym at start", "XMLParser", "xml_parser"},
		{"acronym in middle", "parseXMLFile", "parse_xml_file"},
		{"acronym at end", "parseXML", "parse_xml"},
		{"multiple acronyms", "XMLHTTPRequest", "xmlhttp_request"},
		{"single letter", "A", "a"},
		{"numbers", "Foo2Bar", "foo2_bar"},
		{"already snake_case", "foo_bar", "foo_bar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ToSnakeCase(tt.input)
			if got != tt.want {
				t.Errorf("ToSnakeCase(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestToCamelCase(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty string", "", ""},
		{"single word", "foo", "foo"},
		{"snake_case", "foo_bar", "fooBar"},
		{"three words", "foo_bar_baz", "fooBarBaz"},
		{"already camelCase", "fooBar", "fooBar"},
		{"PascalCase", "FooBar", "fooBar"},
		{"trailing underscore", "foo_bar_", "fooBar"},
		{"leading underscore", "_foo_bar", "FooBar"},
		{"double underscore", "foo__bar", "fooBar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ToCamelCase(tt.input)
			if got != tt.want {
				t.Errorf("ToCamelCase(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestToPascalCase(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty string", "", ""},
		{"single word lowercase", "foo", "Foo"},
		{"single word uppercase", "FOO", "FOO"},
		{"snake_case", "foo_bar", "FooBar"},
		{"three words", "foo_bar_baz", "FooBarBaz"},
		{"already PascalCase", "FooBar", "FooBar"},
		{"camelCase", "fooBar", "FooBar"},
		{"trailing underscore", "foo_bar_", "FooBar"},
		{"leading underscore", "_foo_bar", "FooBar"},
		{"double underscore", "foo__bar", "FooBar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ToPascalCase(tt.input)
			if got != tt.want {
				t.Errorf("ToPascalCase(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestRoundTrip tests that snake_case -> PascalCase -> snake_case is stable
func TestRoundTrip(t *testing.T) {
	tests := []string{
		"foo_bar",
		"foo_bar_baz",
		"xml_parser",
		"parse_xml_file",
	}

	for _, tt := range tests {
		t.Run(tt, func(t *testing.T) {
			pascal := ToPascalCase(tt)
			snake := ToSnakeCase(pascal)
			if snake != tt {
				t.Errorf("RoundTrip(%q) = %q -> %q, want %q", tt, pascal, snake, tt)
			}
		})
	}
}

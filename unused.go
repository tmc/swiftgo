package swiftgo

import (
	"regexp"
	"strings"
)

// SplitByComma splits a string by comma but respects parentheses, brackets, and braces.
func SplitByComma(s string) []string {
	var parts []string
	var current strings.Builder
	depth := 0

	for _, r := range s {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}

		if r == ',' && depth == 0 {
			parts = append(parts, current.String())
			current.Reset()
		} else {
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		parts = append(parts, current.String())
	}
	return parts
}

// FindSplitIndex finds the index of any of the operators, respecting parentheses.
// Returns last occurrence for left-associativity (a + b + c -> (a + b) + c).
// Returns -1 if no operator is found at the top level.
func FindSplitIndex(s string, ops []string) int {
	parenDepth := 0
	// Scan backwards for left-associativity
	for i := len(s) - 1; i >= 0; i-- {
		char := s[i]
		if char == ')' {
			parenDepth++
		} else if char == '(' {
			parenDepth--
		}

		if parenDepth == 0 {
			for _, op := range ops {
				if strings.HasPrefix(s[i:], op) {
					// Check if it's part of a larger operator (e.g., "+" in "+=")
					if i+1 < len(s) && s[i+1] == '=' {
						continue
					}
					// Check for negative number vs subtraction: -5 vs a - 5
					// If - is at start or preceded by op, it's unary
					if op == "-" && (i == 0 || IsOpChar(s[i-1])) {
						continue
					}
					return i
				}
			}
		}
	}
	return -1
}

// IsOpChar returns true if the character is an operator or separator.
func IsOpChar(c byte) bool {
	return strings.ContainsRune("+-*/= (,", rune(c))
}

// GetIndentation extracts the leading whitespace from a line.
func GetIndentation(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	idx := strings.Index(line, trimmed)
	if idx > 0 {
		return line[:idx]
	}
	return ""
}

// IsIncompleteLine returns true if the line appears to be incomplete
// (e.g., ends with an operator or open paren).
func IsIncompleteLine(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	last := s[len(s)-1]
	return strings.ContainsRune("(,+-*/=", rune(last))
}

// StripArgumentLabel removes Swift argument labels from a parameter.
// E.g., "learningRate: 0.01" -> "0.01"
func StripArgumentLabel(arg string) string {
	arg = strings.TrimSpace(arg)
	if idx := strings.Index(arg, ":"); idx != -1 {
		// Check if left side is a simple identifier (label)
		left := strings.TrimSpace(arg[:idx])
		if isIdentifier(left) {
			return strings.TrimSpace(arg[idx+1:])
		}
	}
	return arg
}

// isIdentifier returns true if s is a valid Swift/Go identifier.
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !isLetter(r) && r != '_' {
				return false
			}
		} else {
			if !isLetter(r) && !isDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

func isLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// Capitalize returns s with the first letter capitalized.
func Capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] = r[0] - 32
	}
	return string(r)
}

// IsControlFlowLine returns true if the line is a control flow structure
// that should be preserved as-is.
func IsControlFlowLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "{" || trimmed == "}" ||
		strings.HasPrefix(trimmed, "} else") ||
		strings.HasPrefix(trimmed, "else ")
}

// IsCommentLine returns true if the line is a comment.
func IsCommentLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "//")
}

// ExtractBalanced finds the content inside balanced delimiters.
// It searches for the first occurrence of 'open' and finds the matching 'close'.
// Returns the content inside, and the start/end indices of the delimiters.
// Returns empty string and -1, -1 if not found.
func ExtractBalanced(s string, open, close byte) (content string, start, end int) {
	start = strings.IndexByte(s, open)
	if start == -1 {
		return "", -1, -1
	}

	depth := 0
	for i := start; i < len(s); i++ {
		if s[i] == open {
			depth++
		} else if s[i] == close {
			depth--
			if depth == 0 {
				return s[start+1 : i], start, i + 1
			}
		}
	}
	return "", start, -1
}

// ParseImports extracts import statements from Swift source code.
func ParseImports(src string) []Import {
	var imports []Import
	re := regexp.MustCompile(`(?m)^(@testable\s+)?import\s+(\w+)`)
	for _, match := range re.FindAllStringSubmatch(src, -1) {
		if len(match) > 2 {
			imports = append(imports, Import{
				Module:     strings.TrimSpace(match[2]),
				IsTestable: match[1] != "",
			})
		}
	}
	return imports
}

// HasImport checks if a module is imported.
func HasImport(imports []Import, module string) bool {
	for _, imp := range imports {
		if imp.Module == module {
			return true
		}
	}
	return false
}

// NewTranslatorFromSource creates a translator (stubbed).
func NewTranslatorFromSource(src string) *Translator {
	return NewTranslator()
}

// LoadRulesFromImports is a no-op stub.
func LoadRulesFromImports(t *Translator, src string) {
}

// DefaultTypeMapper returns the standard Swift to Go type mapper.
func DefaultTypeMapper() TypeMapper {
	return &defaultTypeMapper{
		types: map[string]string{
			// Numeric types
			"Float":   "float32",
			"Float32": "float32",
			"Float64": "float64",
			"Double":  "float64",
			"Int":     "int",
			"Int8":    "int8",
			"Int16":   "int16",
			"Int32":   "int32",
			"Int64":   "int64",
			"UInt":    "uint",
			"UInt8":   "uint8",
			"UInt16":  "uint16",
			"UInt32":  "uint32",
			"UInt64":  "uint64",
			// Boolean
			"Bool": "bool",
			// Strings
			"String": "string",
		},
	}
}

// NewExtendableTypeMapper creates a new type mapper that extends the base with custom mappings.
func NewExtendableTypeMapper(base TypeMapper) *ExtendableTypeMapper {
	return &ExtendableTypeMapper{
		base:   base,
		custom: make(map[string]string),
	}
}

// MLXTypeMapper returns a type mapper with MLX-specific mappings.
func MLXTypeMapper() TypeMapper {
	m := NewExtendableTypeMapper(DefaultTypeMapper())
	m.Add("MLXArray", "*mlx.Array")
	return m
}

// SwiftToGoType maps a Swift type name to its Go equivalent.
// Deprecated: Use DefaultTypeMapper().GoType() instead.
func SwiftToGoType(swiftType string) string {
	return DefaultTypeMapper().GoType(swiftType)
}

// SwiftToMLXDtype maps a Swift type name to an MLX dtype constant.
func SwiftToMLXDtype(swiftType string) string {
	dtypeMap := map[string]string{
		"Int":     "mlx.Int64",
		"Int8":    "mlx.Int8",
		"Int16":   "mlx.Int16",
		"Int32":   "mlx.Int32",
		"Int64":   "mlx.Int64",
		"UInt8":   "mlx.Uint8",
		"UInt16":  "mlx.Uint16",
		"UInt32":  "mlx.Uint32",
		"UInt64":  "mlx.Uint64",
		"Float":   "mlx.Float32",
		"Float32": "mlx.Float32",
		"Float64": "mlx.Float64",
		"Double":  "mlx.Float64",
		"Bool":    "mlx.Bool",
	}

	if dtype, ok := dtypeMap[swiftType]; ok {
		return dtype
	}
	return "mlx.Float32"
}

// SwiftDtypeLiteralToMLX maps Swift dtype literals (.int32, .float16) to MLX constants.
func SwiftDtypeLiteralToMLX(literal string) string {
	// Map lowercase dtype name (without dot) to MLX constant
	dtypeMap := map[string]string{
		"int8":       "mlx.Int8",
		"int16":      "mlx.Int16",
		"int32":      "mlx.Int32",
		"int64":      "mlx.Int64",
		"uint8":      "mlx.Uint8",
		"uint16":     "mlx.Uint16",
		"uint32":     "mlx.Uint32",
		"uint64":     "mlx.Uint64",
		"float16":    "mlx.Float16",
		"float32":    "mlx.Float32",
		"float64":    "mlx.Float64",
		"bfloat16":   "mlx.Bfloat16",
		"complex64":  "mlx.Complex64",
		"complex128": "mlx.Complex128",
		"bool":       "mlx.Bool",
	}

	if dtype, ok := dtypeMap[literal]; ok {
		return dtype
	}
	return "mlx." + capitalize(literal)
}

// SwiftFuncToGo maps Swift function names to Go equivalents.
func SwiftFuncToGo(swiftFunc string) string {
	funcMap := map[string]string{
		// Math functions
		"sqrt":    "mlx.Sqrt",
		"square":  "mlx.Square",
		"abs":     "mlx.Abs",
		"maximum": "mlx.Maximum",
		"minimum": "mlx.Minimum",
		"pow":     "mlx.Power",
		"rsqrt":   "mlx.Rsqrt",
		"mean":    "mlx.Mean",
		"exp":     "mlx.Exp",
		"log":     "mlx.Log",
		"cos":     "mlx.Cos",
		"sin":     "mlx.Sin",
		"tan":     "mlx.Tan",
		// Matrix operations
		"addMM":  "mlx.Addmm",
		"matmul": "mlx.Matmul",
		// Array operations
		"asStrided": "mlx.AsStrided",
		"tensordot": "mlx.Tensordot",
		"flatten":   "mlx.Flatten",
		"unflatten": "mlx.Unflatten",
		"zeros":     "mlx.Zeros",
		"quantized": "mlx.Quantized",
	}

	if goFunc, ok := funcMap[swiftFunc]; ok {
		return goFunc
	}
	return swiftFunc
}

// capitalize returns the string with first letter capitalized.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	if s[0] >= 'a' && s[0] <= 'z' {
		return string(s[0]-32) + s[1:]
	}
	return s
}

// NewContext creates a new translation context with defaults.
func NewContext() *Context {
	return &Context{
		ReceiverName: "o",
		MLXPackage:   "mlx",
	}
}

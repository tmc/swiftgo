package ast

// Extended token types for file-level parsing.
// These extend the base tokens in lexer.go without modifying them.
const (
	// Start at 100 to avoid collision with base tokens
	STRUCT TokenType = iota + 100
	ENUM
	PROTOCOL
	EXTENSION
	ACTOR // Swift actor for thread-safe types

	// Access modifiers
	PUBLIC
	PRIVATE
	INTERNAL
	FILEPRIVATE
	OPEN

	// Declaration modifiers
	OVERRIDE
	CONVENIENCE
	REQUIRED
	FINAL
	STATIC
	MUTATING
	NONISOLATED // For actor methods that don't require isolation

	// Initializers
	INIT
)

// extKeywords maps Swift keywords to extended token types.
var extKeywords = map[string]TokenType{
	"struct":      STRUCT,
	"enum":        ENUM,
	"protocol":    PROTOCOL,
	"extension":   EXTENSION,
	"actor":       ACTOR,
	"public":      PUBLIC,
	"private":     PRIVATE,
	"internal":    INTERNAL,
	"fileprivate": FILEPRIVATE,
	"open":        OPEN,
	"override":    OVERRIDE,
	"convenience": CONVENIENCE,
	"required":    REQUIRED,
	"final":       FINAL,
	"static":      STATIC,
	"mutating":    MUTATING,
	"nonisolated": NONISOLATED,
	"init":        INIT,
}

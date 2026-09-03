package ast

// ExtLexer wraps Lexer to add extended token types for file-level parsing.
// It recognizes additional Swift keywords like struct, public, override, etc.
type ExtLexer struct {
	*Lexer
}

// NewExtLexer creates an extended lexer for file-level Swift parsing.
func NewExtLexer(input string) *ExtLexer {
	return &ExtLexer{NewLexer(input)}
}

// NextToken returns the next token, reclassifying identifiers to extended
// keywords when applicable.
func (l *ExtLexer) NextToken() Token {
	tok := l.Lexer.NextToken()

	// Reclassify IDENT tokens to extended keywords
	if tok.Type == IDENT {
		if tt, ok := extKeywords[tok.Literal]; ok {
			tok.Type = tt
		}
	}

	return tok
}

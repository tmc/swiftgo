package ast

import (
	"strings"
	"unicode/utf8"
)

//go:generate go run golang.org/x/tools/cmd/stringer@latest -type=TokenType
type TokenType int

const (
	EOF TokenType = iota
	IDENT
	INT
	FLOAT
	STRING
	LPAREN
	RPAREN
	LBRACE
	RBRACE
	LBRACKET
	RBRACKET
	COMMA
	COLON
	SEMICOLON
	DOT
	ASSIGN
	OP // +, -, *, /, >, <, etc.
	ARROW
	LET
	VAR
	FUNC
	IF
	ELSE
	GUARD
	SWITCH
	CASE
	DEFAULT
	DEFER
	RETURN
	FOR
	IN
	DO
	TRY
	CATCH
	THROW
	CLASS
	IMPORT
	QUESTION
	BANG
	AT // @
	IS    // is (type check)
	AS    // as (type cast)
	ASYNC // async
	AWAIT // await
)

var keywords = map[string]TokenType{
	"let":     LET,
	"var":     VAR,
	"func":    FUNC,
	"if":      IF,
	"else":    ELSE,
	"guard":   GUARD,
	"switch":  SWITCH,
	"case":    CASE,
	"default": DEFAULT,
	"defer":   DEFER,
	"return":  RETURN,
	"for":     FOR,
	"in":      IN,
	"do":      DO,
	"try":     TRY,
	"catch":   CATCH,
	"throw":   THROW,
	"class":   CLASS,
	"import":  IMPORT,
	"is":      IS,
	"as":      AS,
	"async":   ASYNC,
	"await":   AWAIT,
}

type Token struct {
	Type    TokenType
	Literal string
	Pos     int
}

type Lexer struct {
	input        string
	position     int  // current position in input (points to current char)
	readPosition int  // current reading position in input (after current char)
	ch           rune // current char under examination
}

func NewLexer(input string) *Lexer {
	l := &Lexer{input: input}
	l.readChar()
	return l
}

func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0
		l.position = l.readPosition
	} else {
		r, w := utf8.DecodeRuneInString(l.input[l.readPosition:])
		l.ch = r
		l.position = l.readPosition
		l.readPosition += w
	}
}

func (l *Lexer) peekChar() rune {
	if l.readPosition >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.readPosition:])
	return r
}

func (l *Lexer) NextToken() Token {
	l.skipWhitespace()

	var tok Token
	tok.Pos = l.position

	switch l.ch {
	case '(':
		tok = newToken(LPAREN, l.ch)
	case ')':
		tok = newToken(RPAREN, l.ch)
	case '{':
		tok = newToken(LBRACE, l.ch)
	case '}':
		tok = newToken(RBRACE, l.ch)
	case '[':
		tok = newToken(LBRACKET, l.ch)
	case ']':
		tok = newToken(RBRACKET, l.ch)
	case ',':
		tok = newToken(COMMA, l.ch)
	case ':':
		tok = newToken(COLON, l.ch)
	case ';':
		tok = newToken(SEMICOLON, l.ch)
	case '.':
		// Check for comparison operators .<, .>, .==, .!=, .<=, .>=
		next := l.peekChar()
		if next == '<' || next == '>' || next == '=' || next == '!' {
			l.readChar() // move to next char
			if l.ch == '<' {
				// Check for .<=
				if l.peekChar() == '=' {
					l.readChar()
					tok = Token{Type: OP, Literal: ".<="}
					l.readChar()
					return tok
				}
				tok = Token{Type: OP, Literal: ".<"}
				l.readChar()
				return tok
			} else if l.ch == '>' {
				// Check for .>=
				if l.peekChar() == '=' {
					l.readChar()
					tok = Token{Type: OP, Literal: ".>="}
					l.readChar()
					return tok
				}
				tok = Token{Type: OP, Literal: ".>"}
				l.readChar()
				return tok
			} else if l.ch == '=' {
				// Check for .==
				if l.peekChar() == '=' {
					l.readChar()
					tok = Token{Type: OP, Literal: ".=="}
					l.readChar()
					return tok
				}
				// Just .= is assignment, backtrack
				l.position--
				l.readPosition--
				l.ch = '.'
			} else if l.ch == '!' {
				// Check for .!=
				if l.peekChar() == '=' {
					l.readChar()
					tok = Token{Type: OP, Literal: ".!="}
					l.readChar()
					return tok
				}
				// Just .! is not valid, backtrack
				l.position--
				l.readPosition--
				l.ch = '.'
			}
		}

		// Check for range operators ... and ..<
		if l.peekChar() == '.' {
			// Save state to backtrack if needed?
			// Lexer is simple, just peek ahead.
			pos := l.position
			readPos := l.readPosition
			ch := l.ch

			l.readChar() // eat second dot
			if l.ch == '.' {
				if l.peekChar() == '.' {
					l.readChar() // eat third dot
					l.readChar() // advance past it (NextToken normally does this at end)
					tok = Token{Type: OP, Literal: "..."}
					return tok
				} else if l.peekChar() == '<' {
					l.readChar() // move to <
					l.readChar() // advance past < (NextToken normally does this at end)
					tok = Token{Type: OP, Literal: "..<"}
					return tok
				} else {
					// .. not standard swift?
					// Assume .. is not a token, backtrack?
					// Or emit DOT then DOT?
					// Since we don't have backtrack, let's treat .. as two dots or invalid.
					// Actually, simpler logic:
				}
			}
			// Reset if failed
			l.position = pos
			l.readPosition = readPos
			l.ch = ch
			// Fallthrough to DOT
		}
		tok = newToken(DOT, l.ch)
	case '?':
		tok = newToken(QUESTION, l.ch)
	case '!':
		// Check for != (not equal)
		if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "!="}
		} else {
			tok = newToken(BANG, l.ch)
		}
	case '-':
		// Check for -= (compound assignment) or -> (arrow)
		if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "-="}
		} else if l.peekChar() == '>' {
			l.readChar()
			tok = Token{Type: ARROW, Literal: "->"}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '=':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: OP, Literal: string(ch) + string(l.ch)}
		} else {
			tok = newToken(ASSIGN, l.ch)
		}
	case '/':
		if l.peekChar() == '/' {
			l.skipComment()
			return l.NextToken()
		} else if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "/="}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '+':
		// Check for += (compound assignment)
		if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "+="}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '>':
		// Check for >= (greater than or equal)
		if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: ">="}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '<':
		// Check for <= (less than or equal)
		if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "<="}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '*':
		// Check for ** (power operator) or *= (compound assignment)
		if l.peekChar() == '*' {
			l.readChar()
			tok = Token{Type: OP, Literal: "**"}
		} else if l.peekChar() == '=' {
			l.readChar()
			tok = Token{Type: OP, Literal: "*="}
		} else {
			tok = newToken(OP, l.ch)
		}
	case '"':
		// Check for multi-line string: """
		if l.peekChar() == '"' {
			savedPos := l.readPosition
			l.readChar() // second "
			if l.peekChar() == '"' {
				l.readChar() // third "
				tok.Type = STRING
				tok.Literal = l.readMultiLineString()
				return tok
			}
			// Not a triple quote, backtrack to handle as regular string
			l.readPosition = savedPos
			l.position = savedPos - 1
			l.ch = '"'
		}
		tok.Type = STRING
		tok.Literal = l.readString()
		return tok
	case '@':
		tok = newToken(AT, l.ch)
	case '&':
		// Check for && (logical AND)
		if l.peekChar() == '&' {
			l.readChar()
			tok = Token{Type: OP, Literal: "&&"}
			l.readChar()
			return tok
		}
		// Single & (bitwise AND or inout) - treat as operator
		tok = Token{Type: OP, Literal: "&"}
	case '|':
		// Check for || (logical OR)
		if l.peekChar() == '|' {
			l.readChar()
			tok = Token{Type: OP, Literal: "||"}
			l.readChar()
			return tok
		}
		// Single | (bitwise OR) - treat as operator
		tok = Token{Type: OP, Literal: "|"}
	case '%':
		// Modulo operator
		tok = Token{Type: OP, Literal: "%"}
	case '$':
		// Swift closure parameter: $0, $1, etc.
		l.readChar()
		if isDigit(l.ch) {
			// Only read plain digits, not floating point numbers
			// $0.0 should be $0 followed by .0, not a single $0.0 identifier
			position := l.position
			for isDigit(l.ch) {
				l.readChar()
			}
			tok.Type = IDENT
			tok.Literal = "$" + l.input[position:l.position]
			return tok
		}
		// Just $ by itself
		tok.Type = OP
		tok.Literal = "$"
		return tok
	case 0:
		tok.Literal = ""
		tok.Type = EOF
	default:
		if isLetter(l.ch) {
			tok.Literal = l.readIdentifier()
			if tt, ok := keywords[tok.Literal]; ok {
				tok.Type = tt
			} else {
				tok.Type = IDENT
			}
			return tok
		} else if isDigit(l.ch) {
			lit := l.readNumber()
			tok.Literal = lit
			if isFloat(lit) {
				tok.Type = FLOAT
			} else {
				tok.Type = INT
			}
			return tok
		} else {
			tok = newToken(EOF, l.ch)
		}
	}

	l.readChar()
	return tok
}

func newToken(tokenType TokenType, ch rune) Token {
	return Token{Type: tokenType, Literal: string(ch)}
}

func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func (l *Lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
	l.skipWhitespace()
}

func (l *Lexer) readIdentifier() string {
	position := l.position
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

func (l *Lexer) readNumber() string {
	position := l.position
	for isDigit(l.ch) || l.ch == '.' || l.ch == '_' {
		if l.ch == '.' {
			// Check if next char is digit
			if !isDigit(l.peekChar()) {
				// 100.method case: . belongs to next token
				break
			}
		}
		if l.ch == '_' {
			// Underscores in number literals (e.g., 1_000_000)
			// Only consume if followed by a digit
			if !isDigit(l.peekChar()) {
				break
			}
		}
		l.readChar()
	}
	// Handle scientific notation: e+, e-, E+, E-
	if l.ch == 'e' || l.ch == 'E' {
		next := l.peekChar()
		if next == '+' || next == '-' || isDigit(next) {
			l.readChar() // consume 'e' or 'E'
			if l.ch == '+' || l.ch == '-' {
				l.readChar() // consume sign
			}
			for isDigit(l.ch) || l.ch == '_' {
				l.readChar() // consume exponent digits (may have underscores)
			}
		}
	}
	return l.input[position:l.position]
}

func (l *Lexer) readString() string {
	position := l.position
	for {
		l.readChar()
		if l.ch == '"' || l.ch == 0 {
			break
		}
	}
	// Consume closing quote
	if l.ch == '"' {
		l.readChar()
	}
	return l.input[position:l.position]
}

// readMultiLineString reads a Swift multi-line string (triple quoted: """)
// and returns it marked with a special prefix so the generator knows to use backticks.
// We've already consumed the opening """.
func (l *Lexer) readMultiLineString() string {
	l.readChar() // move past the third opening quote

	// Skip the newline after opening """
	if l.ch == '\n' {
		l.readChar()
	} else if l.ch == '\r' {
		l.readChar()
		if l.ch == '\n' {
			l.readChar()
		}
	}

	position := l.position

	// Read until we find closing """
	for {
		if l.ch == 0 {
			break
		}
		if l.ch == '"' {
			// Check for """
			savedPos := l.position
			savedReadPos := l.readPosition
			savedCh := l.ch

			l.readChar()
			if l.ch == '"' {
				l.readChar()
				if l.ch == '"' {
					// Found closing """ - content is from position to savedPos
					content := l.input[position:savedPos]
					l.readChar() // consume final quote
					// Remove trailing whitespace line before closing """
					content = trimTrailingEmptyLine(content)
					// Dedent the content (Swift strips common indentation)
					content = dedentMultilineString(content)
					// Mark as multi-line for generator
					return "MULTILINE:" + content
				}
			}
			// Not closing """, restore position
			l.position = savedPos
			l.readPosition = savedReadPos
			l.ch = savedCh
		}
		l.readChar()
	}

	return "MULTILINE:" + l.input[position:l.position]
}

// trimTrailingEmptyLine removes the trailing whitespace-only line that Swift
// uses for indentation alignment in multi-line strings
func trimTrailingEmptyLine(s string) string {
	// Find last newline
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '\n' {
			// Check if everything after is whitespace
			allWhitespace := true
			for j := i + 1; j < len(s); j++ {
				if s[j] != ' ' && s[j] != '\t' {
					allWhitespace = false
					break
				}
			}
			if allWhitespace {
				return s[:i]
			}
			break
		}
	}
	return s
}

// dedentMultilineString removes common leading whitespace from all lines,
// similar to Swift's multiline string behavior based on closing """ indentation.
func dedentMultilineString(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 0 {
		return s
	}

	// Find minimum indentation of non-empty lines
	minIndent := -1
	for _, line := range lines {
		if len(strings.TrimSpace(line)) == 0 {
			continue // skip empty lines
		}
		indent := 0
		for _, ch := range line {
			if ch == ' ' {
				indent++
			} else if ch == '\t' {
				indent += 4 // treat tabs as 4 spaces
			} else {
				break
			}
		}
		if minIndent < 0 || indent < minIndent {
			minIndent = indent
		}
	}

	if minIndent <= 0 {
		return s
	}

	// Strip common indentation from each line
	var result []string
	for _, line := range lines {
		if len(line) == 0 {
			result = append(result, "")
			continue
		}
		// Count actual characters to remove (handling tabs)
		removed := 0
		pos := 0
		for pos < len(line) && removed < minIndent {
			if line[pos] == ' ' {
				removed++
				pos++
			} else if line[pos] == '\t' {
				removed += 4
				pos++
			} else {
				break
			}
		}
		result = append(result, line[pos:])
	}

	return strings.Join(result, "\n")
}

func isLetter(ch rune) bool {
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || ch == '_'
}

func isDigit(ch rune) bool {
	return '0' <= ch && ch <= '9'
}

func isFloat(s string) bool {
	for _, c := range s {
		if c == '.' || c == 'e' || c == 'E' {
			return true
		}
	}
	return false
}

package ast

import (
	"strings"
)

var precedence = map[TokenType]int{
	ASSIGN:   ASSIGNMENT,
	OP:       SUM, // simplify
	LPAREN:   CALL,
	LBRACE:   CALL, // Trailing closure
	LBRACKET: CALL, // Indexing
	DOT:      SELECTOR,
	QUESTION: TERNARY,
}

// TokenStream abstracts lexers (supports both Lexer and ExtLexer)
type TokenStream interface {
	NextToken() Token
}

type Parser struct {
	l             TokenStream
	curToken      Token
	peekToken     Token
	peekPeekToken Token // Third token lookahead for method ref detection
	errors        []string
	curDoc        strings.Builder // Accumulated doc comments

	// State flags
	inControlFlowCondition bool // True when parsing condition of if/guard/while
}

func NewParser(l TokenStream) *Parser {
	p := &Parser{l: l}
	p.nextToken()
	p.nextToken()
	p.nextToken() // Initialize all three lookahead tokens
	return p
}

func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.peekPeekToken
	p.peekPeekToken = p.l.NextToken()
}

func (p *Parser) ParseProgram() []Decl {
	var decls []Decl
	for p.curToken.Type != EOF {
		decl := p.parseDecl()
		// Check for typed nil interface
		if decl != nil && !isNilDecl(decl) {
			decls = append(decls, decl)
		} else {
			p.nextToken()
		}
	}
	return decls
}

func isNilDecl(d Decl) bool {
	return false
}

func (p *Parser) ParseBody() []Stmt {
	var stmts []Stmt
	for p.curToken.Type != EOF {
		stmt := p.parseStmt()
		if stmt != nil && !isNilStmt(stmt) {
			stmts = append(stmts, stmt)
		} else {
			p.nextToken()
		}
	}
	return stmts
}

func isNilStmt(s Stmt) bool {
	return false
}

// ParseFile parses a complete Swift source file into organized declarations.
// Use with ExtLexer for full file-level keyword support (public, struct, protocol, etc.)
func (p *Parser) ParseFile() *File {
	file := &File{}

	for p.curToken.Type != EOF {
		decl := p.parseDecl()
		if decl != nil {
			switch d := decl.(type) {
			case *ImportDecl:
				file.Imports = append(file.Imports, d)
			case *ClassDecl:
				file.Classes = append(file.Classes, d)
			case *StructDecl:
				file.Structs = append(file.Structs, d)
			case *EnumDecl:
				file.Enums = append(file.Enums, d)
			case *ProtocolDecl:
				file.Protocols = append(file.Protocols, d)
			case *ExtensionDecl:
				file.Extensions = append(file.Extensions, d)
			case *ActorDecl:
				file.Actors = append(file.Actors, d)
			case *FuncDecl:
				file.Functions = append(file.Functions, d)
			case *FullFuncDecl:
				file.Functions = append(file.Functions, &FuncDecl{
					BaseNode: d.BaseNode,
					Name:     d.Name,
					Body:     d.Body,
					Throws:   d.Throws,
				})
			}
		} else {
			p.nextToken()
		}
		p.curDoc.Reset()
	}

	return file
}

func (p *Parser) parseDecl() Decl {
	// Collect Swift attributes like @ModuleInfo, @ParameterInfo, etc.
	// Format: "AttrName" or "AttrName:key" if key is specified
	var attributes []string
	for p.curToken.Type == AT {
		p.nextToken() // skip @
		attrName := p.curToken.Literal
		p.nextToken() // skip attribute name
		// Parse parentheses if present: @SomeAttribute(key: "value")
		if p.curToken.Type == LPAREN {
			// Try to extract key value from @ModuleInfo(key: "name") or @ParameterInfo(key: "name")
			keyValue := p.parseAttributeKey()
			if keyValue != "" {
				attrName = attrName + ":" + keyValue
			}
		}
		attributes = append(attributes, attrName)
	}

	switch p.curToken.Type {
	case IMPORT:
		return p.parseImportDecl()
	case PUBLIC, PRIVATE, INTERNAL, OPEN, FILEPRIVATE:
		// Handle access modifiers for struct/class/enum/protocol/actor/func/var/let/init
		access := p.parseAccessLevel()
		p.nextToken() // Move to next keyword
		switch p.curToken.Type {
		case STRUCT:
			return p.parseStructDecl(access)
		case CLASS:
			decl := p.parseClassDecl()
			if decl != nil && (access == AccessPrivate || access == AccessFilePrivate) {
				decl.IsPrivate = true
			}
			return decl
		case ACTOR:
			return p.parseActorDecl(access)
		case ENUM:
			return p.parseEnumDecl(access)
		case PROTOCOL:
			return p.parseProtocolDecl(access)
		case FUNC:
			fd := p.parseFuncDecl()
			if fd != nil && len(attributes) > 0 {
				fd.Attributes = attributes
			}
			return fd
		case VAR, LET:
			// Handle public/private var/let declarations
			decl := p.parseVarDecl()
			if vd, ok := decl.(*VarDecl); ok {
				vd.IsPublic = (access == AccessPublic)
			}
			return decl
		case INIT:
			// Handle public/private/open init declarations
			return p.parseInitDecl()
		case OVERRIDE:
			// Handle public override init or public override func
			p.nextToken()
			switch p.curToken.Type {
			case INIT:
				return p.parseInitDecl()
			case FUNC:
				return p.parseFuncDecl()
			default:
				return nil
			}
		default:
			return nil
		}
	case OVERRIDE:
		// Handle override init(...) or override func ...
		p.nextToken()
		switch p.curToken.Type {
		case INIT:
			return p.parseInitDecl()
		case FUNC:
			return p.parseFuncDecl()
		default:
			return nil
		}
	case STRUCT:
		return p.parseStructDecl(AccessInternal) // default access
	case CLASS:
		return p.parseClassDecl()
	case ACTOR:
		return p.parseActorDecl(AccessInternal) // default access
	case ENUM:
		return p.parseEnumDecl(AccessInternal) // default access
	case PROTOCOL:
		return p.parseProtocolDecl(AccessInternal) // default access
	case FUNC:
		fd := p.parseFuncDecl()
		if fd != nil && len(attributes) > 0 {
			fd.Attributes = attributes
		}
		return fd
	case VAR, LET:
		decl := p.parseVarDecl()
		// Attach collected attributes to the var declaration
		if vd, ok := decl.(*VarDecl); ok && len(attributes) > 0 {
			vd.Attributes = attributes
		}
		return decl
	case INIT:
		return p.parseInitDecl()
	case NONISOLATED, FINAL, STATIC, MUTATING, CONVENIENCE, REQUIRED:
		// Skip modifier keyword and re-dispatch.
		p.nextToken()
		return p.parseDecl()
	case IDENT:
		// Handle Swift init() or override init() as function declarations
		if p.curToken.Literal == "init" || p.curToken.Literal == "override" {
			return p.parseInitDecl()
		}
		return nil
	default:
		return nil
	}
}

// parseAttributeKey parses @Attribute(key: "value") and returns the key value.
// It expects the current token to be LPAREN.
// Returns empty string if no key is found.
func (p *Parser) parseAttributeKey() string {
	if p.curToken.Type != LPAREN {
		return ""
	}
	p.nextToken() // skip (

	keyValue := ""
	depth := 1
	for depth > 0 && p.curToken.Type != EOF {
		// Look for key: "value" pattern
		if p.curToken.Type == IDENT && p.curToken.Literal == "key" {
			p.nextToken() // skip "key"
			if p.curToken.Type == COLON {
				p.nextToken() // skip :
				if p.curToken.Type == STRING {
					// Extract string value without quotes
					keyValue = p.curToken.Literal
					if len(keyValue) >= 2 && keyValue[0] == '"' && keyValue[len(keyValue)-1] == '"' {
						keyValue = keyValue[1 : len(keyValue)-1]
					}
				}
			}
		}
		if p.curToken.Type == LPAREN {
			depth++
		} else if p.curToken.Type == RPAREN {
			depth--
		}
		p.nextToken()
	}
	return keyValue
}

func (p *Parser) parseImportDecl() *ImportDecl {
	p.nextToken() // skip import
	module := p.curToken.Literal
	p.nextToken()
	return &ImportDecl{Module: module}
}

func (p *Parser) parseClassDecl() *ClassDecl {
	p.nextToken() // skip class
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	// Skip generic parameters if present: class Foo<T> or class Foo<T: Protocol>
	if p.curToken.Type == OP && p.curToken.Literal == "<" {
		depth := 1
		p.nextToken()
		for depth > 0 && p.curToken.Type != EOF {
			if p.curToken.Type == OP && p.curToken.Literal == "<" {
				depth++
			} else if p.curToken.Type == OP && p.curToken.Literal == ">" {
				depth--
			}
			p.nextToken()
		}
	}

	var inherit *Identifier
	if p.curToken.Type == COLON {
		p.nextToken()
		inherit = &Identifier{Name: p.curToken.Literal}
		p.nextToken()

		// Skip generic arguments in base class: class Foo: Base<T> { ... }
		if p.curToken.Type == OP && p.curToken.Literal == "<" {
			depth := 1
			p.nextToken()
			for depth > 0 && p.curToken.Type != EOF {
				if p.curToken.Type == OP && p.curToken.Literal == "<" {
					depth++
				} else if p.curToken.Type == OP && p.curToken.Literal == ">" {
					depth--
				}
				p.nextToken()
			}
		}

		// Skip additional protocol conformances (comma-separated list)
		// Example: class MLP: Module, UnaryLayer { ... }
		// We only track the first (base class/protocol)
		for p.curToken.Type == COMMA {
			p.nextToken() // skip comma

			// Skip protocol name
			if p.curToken.Type == IDENT {
				p.nextToken()
			}

			// Skip generic arguments if protocol has them: Protocol<T>
			if p.curToken.Type == OP && p.curToken.Literal == "<" {
				depth := 1
				p.nextToken()
				for depth > 0 && p.curToken.Type != EOF {
					if p.curToken.Type == OP && p.curToken.Literal == "<" {
						depth++
					} else if p.curToken.Type == OP && p.curToken.Literal == ">" {
						depth--
					}
					p.nextToken()
				}
			}
		}
	}

	if p.curToken.Type != LBRACE {
		return nil
	}
	p.nextToken()

	var members []Decl
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		decl := p.parseDecl()
		if decl != nil {
			members = append(members, decl)
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	// Populate convenience fields for compatibility
	baseClass := ""
	if inherit != nil {
		baseClass = inherit.Name
	}

	var properties []*VarDecl
	var functions []*FuncDecl
	for _, member := range members {
		switch m := member.(type) {
		case *VarDecl:
			properties = append(properties, m)
		case *FuncDecl:
			functions = append(functions, m)
		}
	}

	return &ClassDecl{
		Name:          name,
		Inherit:       inherit,
		Members:       members,
		BaseClass:     baseClass,
		Documentation: p.curDoc.String(),
		Properties:    properties,
		Functions:     functions,
	}
}

// parseAccessLevel parses and returns the access level keyword
func (p *Parser) parseAccessLevel() AccessLevel {
	switch p.curToken.Type {
	case PUBLIC:
		return AccessPublic
	case PRIVATE:
		return AccessPrivate
	case INTERNAL:
		return AccessInternal
	case OPEN:
		return AccessOpen
	case FILEPRIVATE:
		return AccessFilePrivate
	default:
		return AccessInternal
	}
}

// parseStructDecl parses: [public] struct Name: Protocol, Protocol { members }
func (p *Parser) parseStructDecl(access AccessLevel) *StructDecl {
	p.nextToken() // skip struct keyword
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var conforms []*Identifier
	if p.curToken.Type == COLON {
		p.nextToken()
		// Parse protocol conformances (comma-separated)
		for {
			conforms = append(conforms, &Identifier{Name: p.curToken.Literal})
			p.nextToken()
			if p.curToken.Type == COMMA {
				p.nextToken() // skip comma
			} else {
				break
			}
		}
	}

	if p.curToken.Type != LBRACE {
		return nil
	}
	p.nextToken()

	var members []Decl
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		decl := p.parseDecl()
		if decl != nil {
			members = append(members, decl)
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	return &StructDecl{
		Access:   access,
		Name:     name,
		Conforms: conforms,
		Members:  members,
	}
}

// parseActorDecl parses: [public] actor Name: Protocols { members }
// Swift actors provide thread-safe access to mutable state.
// In Go translation, actors become structs with sync.Mutex.
func (p *Parser) parseActorDecl(access AccessLevel) *ActorDecl {
	p.nextToken() // skip actor keyword
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var conforms []*Identifier
	if p.curToken.Type == COLON {
		p.nextToken()
		// Parse protocol conformances (comma-separated)
		for {
			conforms = append(conforms, &Identifier{Name: p.curToken.Literal})
			p.nextToken()
			if p.curToken.Type == COMMA {
				p.nextToken() // skip comma
			} else {
				break
			}
		}
	}

	if p.curToken.Type != LBRACE {
		return nil
	}
	p.nextToken()

	var members []Decl
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		decl := p.parseDecl()
		if decl != nil {
			members = append(members, decl)
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	return &ActorDecl{
		Access:   access,
		Name:     name,
		Conforms: conforms,
		Members:  members,
	}
}

// parseProtocolDecl parses: [public] protocol Name: Inherited { members }
func (p *Parser) parseProtocolDecl(access AccessLevel) *ProtocolDecl {
	p.nextToken() // skip protocol keyword
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var inherits []*Identifier
	if p.curToken.Type == COLON {
		p.nextToken()
		inherits = append(inherits, &Identifier{Name: p.curToken.Literal})
		p.nextToken()
		for p.curToken.Type == COMMA {
			p.nextToken() // skip comma
			inherits = append(inherits, &Identifier{Name: p.curToken.Literal})
			p.nextToken()
		}
	}

	var members []Decl
	if p.curToken.Type == LBRACE {
		p.nextToken()
		for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
			decl := p.parseDecl()
			if decl != nil {
				members = append(members, decl)
			} else {
				p.nextToken()
			}
		}
		if p.curToken.Type == RBRACE {
			p.nextToken()
		}
	}

	return &ProtocolDecl{
		Access:   access,
		Name:     name,
		Inherits: inherits,
		Members:  members,
	}
}

// parseEnumDecl parses: [public] enum Name: RawType, Protocol { cases }
func (p *Parser) parseEnumDecl(access AccessLevel) *EnumDecl {
	p.nextToken() // skip enum keyword
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var rawType *Identifier
	var conforms []*Identifier

	if p.curToken.Type == COLON {
		p.nextToken()
		// First one after colon is either raw type or protocol
		// For CodingKeys, it's: enum CodingKeys: String, CodingKey
		rawType = &Identifier{Name: p.curToken.Literal}
		p.nextToken()

		// Parse additional protocol conformances
		for p.curToken.Type == COMMA {
			p.nextToken() // skip comma
			conforms = append(conforms, &Identifier{Name: p.curToken.Literal})
			p.nextToken()
		}
	}

	if p.curToken.Type != LBRACE {
		return nil
	}
	p.nextToken()

	var cases []*EnumCase
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		if p.curToken.Type == CASE {
			enumCase := p.parseEnumCase()
			if enumCase != nil {
				cases = append(cases, enumCase)
			}
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	return &EnumDecl{
		Access:   access,
		Name:     name,
		RawType:  rawType,
		Conforms: conforms,
		Cases:    cases,
	}
}

// parseEnumCase parses: case name = "value"
func (p *Parser) parseEnumCase() *EnumCase {
	p.nextToken() // skip case keyword
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var rawValue Expr
	if p.curToken.Type == ASSIGN {
		p.nextToken() // skip =
		rawValue = p.parseExpression(LOWEST)
	}

	return &EnumCase{
		Name:     name,
		RawValue: rawValue,
	}
}

func (p *Parser) parseInitDecl() *FuncDecl {
	// Parse Swift init() or override init()
	startPos := p.curToken.Pos

	// Skip "override" if present
	if p.curToken.Literal == "override" {
		p.nextToken()
	}

	// Now at "init"
	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	// Parse parameters (same logic as parseFuncDecl)
	var params []FuncParam
	if p.curToken.Type == LPAREN {
		p.nextToken() // skip (
		for p.curToken.Type != RPAREN && p.curToken.Type != EOF {
			// Parse parameter: Swift supports these formats:
			// - _ paramName: Type (underscore external label)
			// - externalLabel paramName: Type (named external label)
			// - paramName: Type (same external and internal name)

			// Skip underscore external label
			if p.curToken.Literal == "_" {
				p.nextToken()
			}

			// Get first identifier
			paramName := ""
			if p.curToken.Type == IDENT {
				paramName = p.curToken.Literal
				p.nextToken()
			}

			// Check if there's another identifier before the colon (external label case)
			// e.g., "to encoder: Type" -> to is external, encoder is internal
			if p.curToken.Type == IDENT {
				// First identifier was external label, this one is the internal name
				paramName = p.curToken.Literal
				p.nextToken()
			}

			// Skip colon
			if p.curToken.Type == COLON {
				p.nextToken()
			}
			// Collect type tokens until comma, rparen, or default value (=)
			// Must track both bracket depth (for array types [T]) and paren depth (for tuple types (A, B))
			typeTokens := ""
			bracketDepth := 0
			parenDepth := 0
			for p.curToken.Type != EOF {
				if bracketDepth == 0 && parenDepth == 0 && (p.curToken.Type == COMMA || p.curToken.Type == RPAREN || p.curToken.Type == ASSIGN) {
					break
				}
				if p.curToken.Type == LBRACKET {
					bracketDepth++
				} else if p.curToken.Type == RBRACKET {
					bracketDepth--
				}
				if p.curToken.Type == LPAREN {
					parenDepth++
				} else if p.curToken.Type == RPAREN {
					parenDepth--
				}
				typeTokens += p.curToken.Literal
				p.nextToken()
			}
			// Skip default value if present (e.g., = 1, = true)
			if p.curToken.Type == ASSIGN {
				p.nextToken() // skip =
				// Skip the default value expression until comma or rparen
				parenDepth := 0
				for p.curToken.Type != EOF {
					if parenDepth == 0 && (p.curToken.Type == COMMA || p.curToken.Type == RPAREN) {
						break
					}
					if p.curToken.Type == LPAREN {
						parenDepth++
					} else if p.curToken.Type == RPAREN {
						parenDepth--
					}
					p.nextToken()
				}
			}
			if paramName != "" && typeTokens != "" {
				params = append(params, FuncParam{Name: paramName, Type: SwiftTypeToGoType(typeTokens)})
			}
			if p.curToken.Type == COMMA {
				p.nextToken()
			}
		}
		p.nextToken() // skip )
	}

	body := p.parseBlockStmt()

	return &FuncDecl{
		BaseNode: BaseNode{StartPos: startPos},
		Name:     name,
		Params:   params,
		Body:     body,
	}
}

func (p *Parser) parseFuncDecl() *FuncDecl {
	// func name(_ x: Type, y: Type) -> ReturnType { ... }
	startPos := p.curToken.Pos
	p.nextToken() // skip func

	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var params []FuncParam
	if p.curToken.Type == LPAREN {
		p.nextToken() // skip (
		for p.curToken.Type != RPAREN && p.curToken.Type != EOF {
			// Parse parameter: Swift supports these formats:
			// - _ paramName: Type (underscore external label)
			// - externalLabel paramName: Type (named external label)
			// - paramName: Type (same external and internal name)

			// Skip underscore external label
			if p.curToken.Literal == "_" {
				p.nextToken()
			}

			// Get first identifier
			paramName := ""
			if p.curToken.Type == IDENT {
				paramName = p.curToken.Literal
				p.nextToken()
			}

			// Check if there's another identifier before the colon (external label case)
			// e.g., "to encoder: Type" -> to is external, encoder is internal
			if p.curToken.Type == IDENT {
				// First identifier was external label, this one is the internal name
				paramName = p.curToken.Literal
				p.nextToken()
			}

			// Skip colon
			if p.curToken.Type == COLON {
				p.nextToken()
			}
			// Collect type tokens until comma, rparen, or default value (=)
			// Must track both bracket depth (for array types [T]) and paren depth (for tuple types (A, B))
			typeTokens := ""
			bracketDepth := 0
			parenDepth := 0
			for p.curToken.Type != EOF {
				if bracketDepth == 0 && parenDepth == 0 && (p.curToken.Type == COMMA || p.curToken.Type == RPAREN || p.curToken.Type == ASSIGN) {
					break
				}
				if p.curToken.Type == LBRACKET {
					bracketDepth++
				} else if p.curToken.Type == RBRACKET {
					bracketDepth--
				}
				if p.curToken.Type == LPAREN {
					parenDepth++
				} else if p.curToken.Type == RPAREN {
					parenDepth--
				}
				typeTokens += p.curToken.Literal
				p.nextToken()
			}
			// Skip default value if present (e.g., = #filePath, = #line)
			if p.curToken.Type == ASSIGN {
				p.nextToken() // skip =
				// Skip the default value expression until comma or rparen
				parenDepth := 0
				for p.curToken.Type != EOF {
					if parenDepth == 0 && (p.curToken.Type == COMMA || p.curToken.Type == RPAREN) {
						break
					}
					if p.curToken.Type == LPAREN {
						parenDepth++
					} else if p.curToken.Type == RPAREN {
						parenDepth--
					}
					p.nextToken()
				}
			}
			// Skip Swift debug params (StaticString, UInt with defaults are XCTest helpers)
			isDebugParam := typeTokens == "StaticString" || (typeTokens == "UInt" && paramName == "line")
			if paramName != "" && typeTokens != "" && !isDebugParam {
				params = append(params, FuncParam{Name: paramName, Type: SwiftTypeToGoType(typeTokens)})
			}
			if p.curToken.Type == COMMA {
				p.nextToken()
			}
		}
		p.nextToken() // skip )
	}

	// Check for async
	isAsync := false
	if p.curToken.Type == ASYNC {
		p.nextToken()
		isAsync = true
	}

	// Check for throws
	throws := false
	if p.curToken.Type == IDENT && p.curToken.Literal == "throws" {
		p.nextToken()
		throws = true
	}

	// Parse return type
	returnType := ""
	if p.curToken.Type == ARROW {
		p.nextToken() // skip ->
		// Collect return type tokens
		// Stop on LBRACE (function body), RBRACE (protocol method with no body),
		// or keywords that start new declarations (VAR, FUNC, LET, etc.)
		bracketDepth := 0
		parenDepth := 0
		for p.curToken.Type != LBRACE && p.curToken.Type != EOF {
			// Stop on RBRACE only if we're not inside parentheses (tuple return types)
			if p.curToken.Type == RBRACE && parenDepth == 0 {
				break
			}
			// Stop on keywords that start new declarations (unless inside parens/brackets)
			if parenDepth == 0 && bracketDepth == 0 {
				switch p.curToken.Type {
				case VAR, LET, FUNC, AT: // AT for @discardableResult etc.
					goto done
				}
			}
			if p.curToken.Type == LBRACKET {
				bracketDepth++
			} else if p.curToken.Type == RBRACKET {
				bracketDepth--
			}
			if p.curToken.Type == LPAREN {
				parenDepth++
			} else if p.curToken.Type == RPAREN {
				parenDepth--
			}
			returnType += p.curToken.Literal
			p.nextToken()
		}
	done:
		// Don't convert type here - let generator handle mapping via mapType
		// returnType = SwiftTypeToGoType(returnType)
	}

	body := p.parseBlockStmt()

	return &FuncDecl{
		BaseNode:   BaseNode{StartPos: startPos},
		Name:       name,
		Params:     params,
		ReturnType: returnType,
		Body:       body,
		Async:      isAsync,
		Throws:     throws,
	}
}

// parseAwaitExpression parses Swift await expressions.
// Swift: await foo()
// Transforms to UnaryExpr with Op="await"
func (p *Parser) parseAwaitExpression() Expr {
	p.nextToken() // skip "await"
	x := p.parseExpression(PREFIX)
	return &UnaryExpr{Op: "await", X: x}
}

func (p *Parser) parseStmt() Stmt {
	// Skip Swift attributes like @Sendable, @discardableResult, etc.
	for p.curToken.Type == AT {
		p.nextToken() // skip @
		if p.curToken.Type == IDENT {
			p.nextToken() // skip attribute name
		}
		// Skip attribute arguments if present
		if p.curToken.Type == LPAREN {
			depth := 1
			p.nextToken()
			for depth > 0 && p.curToken.Type != EOF {
				if p.curToken.Type == LPAREN {
					depth++
				} else if p.curToken.Type == RPAREN {
					depth--
				}
				p.nextToken()
			}
		}
	}

	switch p.curToken.Type {
	case VAR, LET:
		v := p.parseVarDeclStmt()
		if v == nil {
			return nil
		}
		return v
	case IF:
		v := p.parseIfStmt()
		if v == nil {
			return nil
		}
		return v
	case GUARD:
		v := p.parseGuardStmt()
		if v == nil {
			return nil
		}
		return v
	case SWITCH:
		v := p.parseSwitchStmt()
		if v == nil {
			return nil
		}
		return v
	case FOR:
		v := p.parseForStmt()
		if v == nil {
			return nil
		}
		return v
	case DEFER:
		v := p.parseDeferStmt()
		if v == nil {
			return nil
		}
		return v
	case DO:
		v := p.parseDoStmt()
		if v == nil {
			return nil
		}
		return v
	case FUNC:
		// Handle function declarations inside test bodies
		fd := p.parseFuncDecl()
		if fd == nil {
			return nil
		}
		return &DeclStmt{Decl: fd}
	case CLASS:
		// Handle class declarations inside test bodies
		cd := p.parseClassDecl()
		if cd == nil {
			return nil
		}
		return &DeclStmt{Decl: cd}
	case RETURN:
		v := p.parseReturnStmt()
		if v == nil {
			return nil
		}
		return v
	case LBRACE:
		v := p.parseBlockStmt()
		if v == nil {
			return nil
		}
		return v
	case SEMICOLON:
		return nil
	default:
		v := p.parseExprStmt()
		if v == nil {
			return nil
		}
		return v
	}
}

func (p *Parser) parseType() Expr {
	// Handle array/slice type: [ElementType] or dictionary type: [Key: Value]
	if p.curToken.Type == LBRACKET {
		p.nextToken() // consume '['
		keyOrElemType := p.parseType()

		// Check for dictionary type: [Key: Value]
		if p.curToken.Type == COLON {
			p.nextToken() // consume ':'
			valueType := p.parseType()
			if p.curToken.Type == RBRACKET {
				p.nextToken() // consume ']'
			}
			mapType := &MapType{Key: keyOrElemType, Value: valueType}

			// Check for optional: [Key: Value]?
			if p.curToken.Type == QUESTION {
				p.nextToken()
				return &OptionalType{Type: mapType}
			}
			return mapType
		}

		// Otherwise it's a slice type: [ElementType]
		if p.curToken.Type == RBRACKET {
			p.nextToken() // consume ']'
		}
		sliceType := &SliceType{Elem: keyOrElemType}

		// Check for optional: [Type]?
		if p.curToken.Type == QUESTION {
			p.nextToken()
			return &OptionalType{Type: sliceType}
		}
		return sliceType
	}

	// Handle function type: (ParamTypes) -> ReturnType OR Tuple type: (Type1, Type2)
	if p.curToken.Type == LPAREN {
		// We need to look ahead to see if there is an arrow '->' after the closing paren
		// However, since we are a single-pass parser, we'll parse it as a function type candidate
		// and if it doesn't have a return type, we treat it as a tuple type (if it has multiple params)
		// or a parenthesized type (if single param).

		funcType := p.parseFuncType()

		// If parseFuncType returns a FuncType, check if it actually had a return arrow
		// If not, and it has multiple params, it's a tuple.
		if ft, ok := funcType.(*FuncType); ok {
			if len(ft.Results) == 0 {
				// No return type - could be a tuple or parenthesized expression
				if len(ft.Params) > 1 {
					// Multiple elements, no return -> Tuple
					// Convert params to tuple elements (TypeExpr list)
					return ft
				} else if len(ft.Params) == 1 {
					// Single element, no return -> Parenthesized type
					return &ParenExpr{X: ft.Params[0]}
				} else {
					// Empty parens () -> Void
					return &TypeExpr{Name: "Void"}
				}
			}
		}
		return funcType
	}

	if p.curToken.Type != IDENT {
		return nil
	}
	name := p.curToken.Literal
	p.nextToken()

	// Check for generic type: TypeName<T1, T2, ...>
	if p.curToken.Type == OP && p.curToken.Literal == "<" {
		p.nextToken() // consume '<'

		var generics []Expr
		depth := 1
		for depth > 0 && p.curToken.Type != EOF {
			// Parse type parameter (recursively to handle nested generics)
			if p.curToken.Type == IDENT || p.curToken.Type == LBRACKET || p.curToken.Type == LPAREN {
				typeParam := p.parseType()
				if typeParam != nil {
					generics = append(generics, typeParam)
				}
			}

			// Handle comma between type params
			if p.curToken.Type == COMMA {
				p.nextToken()
				continue
			}

			// Handle closing >
			if p.curToken.Type == OP && p.curToken.Literal == ">" {
				depth--
				if depth == 0 {
					p.nextToken() // consume '>'
					break
				}
			}

			// Handle nested <
			if p.curToken.Type == OP && p.curToken.Literal == "<" {
				depth++
				p.nextToken()
				continue
			}

			// Unexpected token - break to avoid infinite loop
			if p.curToken.Type != IDENT && p.curToken.Type != COMMA &&
				!(p.curToken.Type == OP && (p.curToken.Literal == ">" || p.curToken.Literal == "<")) {
				break
			}
		}

		typeExpr := &TypeExpr{
			Name:     name,
			Generics: generics,
		}

		// Check for optional: Type<T>?
		if p.curToken.Type == QUESTION {
			p.nextToken()
			return &OptionalType{Type: typeExpr}
		}
		return typeExpr
	}

	id := &Identifier{Name: name}

	if p.curToken.Type == QUESTION {
		p.nextToken()
		return &OptionalType{Type: id}
	}
	return id
}

// parseFuncType parses Swift function types: (ParamTypes) -> ReturnType
// It also handles tuple types (T1, T2) which look like function params without a return
func (p *Parser) parseFuncType() Expr {
	p.nextToken() // consume '('

	var params []Expr
	for p.curToken.Type != RPAREN && p.curToken.Type != EOF {
		paramType := p.parseType()
		if paramType != nil {
			params = append(params, paramType)
		}
		if p.curToken.Type == COMMA {
			p.nextToken()
		}
	}
	if p.curToken.Type == RPAREN {
		p.nextToken() // consume ')'
	}

	// Check for -> return type
	var results []Expr
	if p.curToken.Type == ARROW {
		p.nextToken() // consume '->'
		returnType := p.parseType()
		if returnType != nil {
			results = append(results, returnType)
		}
	}

	return &FuncType{
		Params:  params,
		Results: results,
	}
}

func (p *Parser) parseVarDecl() Decl {
	tok := p.curToken.Literal
	p.nextToken()

	// Check for tuple destructuring: let (a, b) = ...
	if p.curToken.Type == LPAREN {
		return p.parseTupleVarDecl(tok)
	}

	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken()

	var typeExpr Expr
	if p.curToken.Type == COLON {
		p.nextToken()
		typeExpr = p.parseType()
	}

	var value Expr
	var computedBody *BlockStmt

	// Handle braces: could be protocol accessor or computed property body
	if p.curToken.Type == LBRACE {
		// Peek ahead to distinguish:
		// - { get } or { get set } - protocol accessor (skip)
		// - { expression body } - computed property (parse)

		// Save position to check first token
		savedPos := p.curToken.Pos
		p.nextToken() // skip {

		// Check if it's a simple protocol accessor pattern
		isAccessor := false
		if p.curToken.Type == IDENT && (p.curToken.Literal == "get" || p.curToken.Literal == "set") {
			// Look ahead - if next is } or "set", it's an accessor
			if p.peekToken.Type == RBRACE {
				isAccessor = true
			} else if p.peekToken.Type == IDENT && p.peekToken.Literal == "set" {
				isAccessor = true
			}
		}

		if isAccessor {
			// Skip protocol accessor: { get } or { get set }
			for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
				p.nextToken()
			}
			if p.curToken.Type == RBRACE {
				p.nextToken() // skip }
			}
		} else {
			// Parse as computed property body
			// Reset to the brace and parse block
			p.curToken.Pos = savedPos
			p.curToken.Type = LBRACE
			p.curToken.Literal = "{"
			computedBody = p.parseBlockStmt()
		}
	}

	// Handle stored property with initializer
	if p.curToken.Type == ASSIGN {
		p.nextToken()
		value = p.parseExpression(LOWEST)
		// Advance past the parsed expression - parseExpression leaves curToken on the
		// last token of the expression, we need to move to the next token
		p.nextToken()
	}

	// Skip semicolons if present
	if p.curToken.Type == SEMICOLON {
		p.nextToken()
	}

	return &VarDecl{
		Tok:          tok,
		Name:         name,
		Type:         typeExpr,
		Value:        value,
		ComputedBody: computedBody,
	}
}

func (p *Parser) parseTupleVarDecl(tok string) *TupleVarDecl {
	p.nextToken() // consume '('

	var names []*Identifier
	for p.curToken.Type != RPAREN && p.curToken.Type != EOF {
		if p.curToken.Type == IDENT {
			names = append(names, &Identifier{Name: p.curToken.Literal})
		}
		p.nextToken()
		if p.curToken.Type == COMMA {
			p.nextToken()
		}
	}
	p.nextToken() // consume ')'

	var value Expr
	if p.curToken.Type == ASSIGN {
		p.nextToken()
		value = p.parseExpression(LOWEST)
	}

	if p.peekToken.Type == SEMICOLON {
		p.nextToken()
	}
	p.nextToken() // consume last token

	return &TupleVarDecl{
		Tok:   tok,
		Names: names,
		Value: value,
	}
}

func (p *Parser) parseVarDeclStmt() *DeclStmt {
	decl := p.parseVarDecl()
	if decl == nil {
		return nil
	}
	return &DeclStmt{Decl: decl}
}

func (p *Parser) parseIfStmt() *IfStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip if

	// Check for "if let" or "if var" optional binding pattern
	if p.curToken.Type == LET || p.curToken.Type == VAR {
		return p.parseIfLetAsIfStmt(startPos)
	}

	// Use parseIfCondition instead of parseExpression to avoid
	// treating { as a trailing closure (e.g., "if nesterov { }")
	cond := p.parseIfCondition()

	if p.peekToken.Type == LBRACE {
		p.nextToken()
	}
	body := p.parseBlockStmt()

	var elseStmt Stmt
	if p.curToken.Type == ELSE {
		p.nextToken() // skip else

		if p.curToken.Type == IF {
			v := p.parseIfStmt()
			if v != nil {
				elseStmt = v
			}
		} else {
			v := p.parseBlockStmt()
			if v != nil {
				elseStmt = v
			}
		}
	}

	return &IfStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Cond:     cond,
		Body:     body,
		Else:     elseStmt,
	}
}

func (p *Parser) parseIfExpression() *IfExpr {
	startPos := p.curToken.Pos
	p.nextToken() // skip if

	if p.curToken.Type == LET || p.curToken.Type == VAR {
		return p.parseIfLetAsIfExpr(startPos)
	}

	cond := p.parseIfCondition()

	if p.peekToken.Type == LBRACE {
		p.nextToken()
	}
	body := p.parseBlockStmt()

	var elseStmt Stmt
	if p.curToken.Type == ELSE {
		p.nextToken() // skip else
		if p.curToken.Type == IF {
			elseStmt = p.parseIfExpression()
		} else {
			elseStmt = p.parseBlockStmt()
		}
	}
	return &IfExpr{BaseNode: BaseNode{StartPos: startPos}, Cond: cond, Then: body, Else: elseStmt}
}

func (p *Parser) parseIfLetAsIfExpr(startPos int) *IfExpr {
	// Parse the if-let bindings and additional conditions
	var bindings []*IfLetBinding
	var conditions []Expr

	for {
		if p.curToken.Type != LET && p.curToken.Type != VAR {
			break
		}
		p.nextToken() // skip "let" or "var"

		binding := p.parseIfLetBinding()
		if binding != nil {
			bindings = append(bindings, binding)
		}

		if p.curToken.Type == COMMA || p.peekToken.Type == COMMA ||
			p.curToken.Type == SEMICOLON || p.peekToken.Type == SEMICOLON {
			if p.curToken.Type == COMMA || p.curToken.Type == SEMICOLON {
				p.nextToken()
			} else {
				p.nextToken()
				p.nextToken()
			}

			if p.curToken.Type != LET && p.curToken.Type != VAR {
				for {
					cond := p.parseIfCondition()
					if cond != nil {
						conditions = append(conditions, cond)
					}
					if p.curToken.Type == COMMA || p.peekToken.Type == COMMA ||
						p.curToken.Type == SEMICOLON || p.peekToken.Type == SEMICOLON {
						if p.curToken.Type == COMMA || p.curToken.Type == SEMICOLON {
							p.nextToken()
						} else {
							p.nextToken()
							p.nextToken()
						}
					} else {
						break
					}
				}
				break
			}
		} else {
			break
		}
	}

	if p.peekToken.Type == LBRACE {
		p.nextToken()
	}
	body := p.parseBlockStmt()

	var elseStmt Stmt
	if p.curToken.Type == ELSE {
		p.nextToken() // skip else
		if p.curToken.Type == IF {
			elseStmt = p.parseIfExpression()
		} else {
			elseStmt = p.parseBlockStmt()
		}
	}

	return &IfExpr{
		BaseNode: BaseNode{StartPos: startPos},
		Cond:     &IfLetExpr{Bindings: bindings, Conditions: conditions},
		Then:     body,
		Else:     elseStmt,
	}
}

// parseIfLetAsIfStmt parses "if let x = expr { ... }" and returns an IfStmt
// with the Cond being an IfLetExpr that can be handled during code generation.
// This is called after "if" when the next token is "let".
func (p *Parser) parseIfLetAsIfStmt(startPos int) *IfStmt {
	// Parse the if-let bindings and additional conditions (can be comma-separated)
	// Swift: if let x = expr, let y = expr2, condition { ... }
	var bindings []*IfLetBinding
	var conditions []Expr

	for {
		if p.curToken.Type != LET && p.curToken.Type != VAR {
			break
		}
		// Capture token type (let vs var) if we want to store it (not currently used in binding?)
		// TupleVarDecl has Tok, IfLetBinding doesn't.
		// We treat them identically for now regarding null checks.
		p.nextToken() // skip "let" or "var"

		binding := p.parseIfLetBinding()
		if binding != nil {
			bindings = append(bindings, binding)
		}

		// Check for comma or semicolon (multiple bindings or conditions)
		// Swift supports both: if let x = a, y { } and if let x = a; y { }
		if p.curToken.Type == COMMA || p.peekToken.Type == COMMA ||
			p.curToken.Type == SEMICOLON || p.peekToken.Type == SEMICOLON {
			if p.curToken.Type == COMMA || p.curToken.Type == SEMICOLON {
				p.nextToken() // skip comma/semicolon
			} else {
				p.nextToken() // move to comma/semicolon
				p.nextToken() // skip comma/semicolon
			}

			// Check if the next item is another binding or a condition
			// If it's not "let" or "var", it's a condition
			if p.curToken.Type != LET && p.curToken.Type != VAR {
				// Parse remaining conditions
				for {
					cond := p.parseIfCondition()
					if cond != nil {
						conditions = append(conditions, cond)
					}

					// Check for more comma/semicolon-separated conditions
					if p.curToken.Type == COMMA || p.peekToken.Type == COMMA ||
						p.curToken.Type == SEMICOLON || p.peekToken.Type == SEMICOLON {
						if p.curToken.Type == COMMA || p.curToken.Type == SEMICOLON {
							p.nextToken() // skip comma/semicolon
						} else {
							p.nextToken() // move to comma/semicolon
							p.nextToken() // skip comma/semicolon
						}
					} else {
						break
					}
				}
				break
			}
		} else {
			break
		}
	}

	// Parse body
	if p.peekToken.Type == LBRACE {
		p.nextToken()
	}
	body := p.parseBlockStmt()

	// Parse else
	var elseStmt Stmt
	if p.curToken.Type == ELSE {
		p.nextToken() // skip else

		if p.curToken.Type == IF {
			v := p.parseIfStmt()
			if v != nil {
				elseStmt = v
			}
		} else {
			v := p.parseBlockStmt()
			if v != nil {
				elseStmt = v
			}
		}
	}

	// Return as IfStmt with IfLetExpr as the condition
	return &IfStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Cond:     &IfLetExpr{Bindings: bindings, Conditions: conditions},
		Body:     body,
		Else:     elseStmt,
	}
}

// parseIfLetBinding parses a single "let x = expr" or "let x = expr as? Type" binding
func (p *Parser) parseIfLetBinding() *IfLetBinding {
	if p.curToken.Type != IDENT {
		return nil
	}

	name := &Identifier{Name: p.curToken.Literal}
	p.nextToken() // move past name

	// Expect "=" or check for shorthand (if let x)
	if p.curToken.Type != ASSIGN {
		// Shorthand syntax: "if let x" is equivalent to "if let x = x"
		// Only valid if we stopped at COMMA, SEMICOLON, LBRACE, or AS?
		// Actually if next token is NOT assign, we can assume shorthand.

		// Value is the identifier itself
		value := &Identifier{Name: name.Name}

		return &IfLetBinding{
			Name:     name,
			Value:    value,
			TypeCast: nil,
		}
	}
	p.nextToken() // skip "="

	// Parse the value expression (stop at comma, LBRACE, or "as")
	value := p.parseIfLetValue()

	var typeCast *Identifier
	// Check for "as? Type" pattern
	if p.curToken.Type == AS || (p.peekToken.Type == AS) {
		if p.peekToken.Type == AS {
			p.nextToken()
		}
		p.nextToken() // skip "as"

		// Check for "?" (optional cast)
		if p.curToken.Type == QUESTION || p.curToken.Literal == "?" {
			p.nextToken() // skip "?"
		}

		// Parse the type name
		if p.curToken.Type == IDENT {
			typeCast = &Identifier{Name: p.curToken.Literal}
			p.nextToken() // move past type
		}
	}

	return &IfLetBinding{
		Name:     name,
		Value:    value,
		TypeCast: typeCast,
	}
}

// parseIfLetValue parses the value expression in an if-let binding,
// stopping at comma, LBRACE, or "as" keyword
func (p *Parser) parseIfLetValue() Expr {
	// if let x = expr { ... } - expr cannot have trailing closure at top level
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = true
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	prefix := p.prefixParseFn(p.curToken.Type)
	if prefix == nil {
		return nil
	}
	leftExp := prefix()

	// Parse operators and selectors, but stop at special tokens
	for {
		// Stop conditions for if-let and guard-let
		if p.peekToken.Type == COMMA || p.peekToken.Type == LBRACE {
			break
		}
		if p.peekToken.Type == AS {
			break
		}
		// Stop at ELSE for guard-let pattern
		if p.peekToken.Type == ELSE {
			break
		}
		// Stop at SEMICOLON for optional binding with conditions
		if p.peekToken.Type == SEMICOLON {
			break
		}

		prec := p.peekPrecedence()
		if prec <= LOWEST {
			break
		}

		infix := p.infixParseFn(p.peekToken.Type)
		if infix == nil {
			break
		}
		p.nextToken()
		leftExp = infix(leftExp)
	}

	return leftExp
}

func (p *Parser) parseGuardStmt() *GuardStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip guard

	var cond Expr

	// Check for "guard let" pattern
	if p.curToken.Type == LET {
		p.nextToken() // skip "let"

		// Parse the if-let binding
		binding := p.parseIfLetBinding()

		// Create an IfLetExpr with a single binding
		if binding != nil {
			cond = &IfLetExpr{Bindings: []*IfLetBinding{binding}}
		}

		// After parsing binding, advance to ELSE
		// parseIfLetBinding leaves us at the last token of the value
		if p.peekToken.Type == ELSE || p.curToken.Type == ELSE {
			if p.peekToken.Type == ELSE {
				p.nextToken() // move to ELSE
			}
		}
	} else {
		cond = p.parseExpression(LOWEST)
	}

	if p.curToken.Type == ELSE {
		p.nextToken() // skip else
	}

	if p.curToken.Type != LBRACE {
		// Error or handle single statement
	}

	body := p.parseBlockStmt()

	return &GuardStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Cond:     cond,
		Body:     body,
	}
}

func (p *Parser) parseDeferStmt() *DeferStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip defer

	if p.curToken.Type == LBRACE {
		body := p.parseBlockStmt()
		return &DeferStmt{
			BaseNode: BaseNode{StartPos: startPos},
			Body:     body,
		}
	}
	return nil
}

// parseDoStmt parses Swift "do { ... } catch { ... }" blocks.
// Returns either a *BlockStmt (simple do block) or *TryCatchStmt (do/catch).
func (p *Parser) parseDoStmt() Stmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip "do"

	if p.curToken.Type != LBRACE {
		return nil
	}

	body := p.parseBlockStmt()

	// Check for catch block
	if p.curToken.Type == CATCH {
		p.nextToken() // skip "catch"

		// Swift catch can optionally bind the error: catch let error { ... }
		// or just catch { ... } (error is implicitly available as "error")
		var catchBody *BlockStmt
		if p.curToken.Type == LBRACE {
			catchBody = p.parseBlockStmt()
		} else if p.curToken.Type == LET {
			// catch let error { ... } - skip the binding
			p.nextToken() // skip "let"
			if p.curToken.Type == IDENT {
				p.nextToken() // skip error name
			}
			if p.curToken.Type == LBRACE {
				catchBody = p.parseBlockStmt()
			}
		}

		return &TryCatchStmt{
			BaseNode:  BaseNode{StartPos: startPos},
			Body:      body,
			CatchBody: catchBody,
			ErrorVar:  "err",
		}
	}

	return body
}

func (p *Parser) parseSwitchStmt() *SwitchStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip switch
	tag := p.parseExpression(LOWEST)

	if p.curToken.Type != LBRACE {
		if p.peekToken.Type == LBRACE {
			p.nextToken()
		}
	}
	p.nextToken() // enter brace

	var cases []*CaseClause
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		if p.curToken.Type == CASE {
			p.nextToken()
			var exprs []Expr
			exprs = append(exprs, p.parseExpression(LOWEST))
			for p.peekToken.Type == COMMA {
				p.nextToken()
				p.nextToken()
				exprs = append(exprs, p.parseExpression(LOWEST))
			}
			if p.peekToken.Type == COLON {
				p.nextToken()
				p.nextToken()
			}
			var stmts []Stmt
			for p.curToken.Type != CASE && p.curToken.Type != DEFAULT && p.curToken.Type != RBRACE && p.curToken.Type != EOF {
				stmt := p.parseStmt()
				if stmt != nil {
					stmts = append(stmts, stmt)
				} else {
					p.nextToken()
				}
			}
			cases = append(cases, &CaseClause{List: exprs, Body: stmts})
		} else if p.curToken.Type == DEFAULT {
			p.nextToken() // default
			if p.curToken.Type == COLON {
				p.nextToken()
			}
			var stmts []Stmt
			for p.curToken.Type != CASE && p.curToken.Type != DEFAULT && p.curToken.Type != RBRACE && p.curToken.Type != EOF {
				stmt := p.parseStmt()
				if stmt != nil {
					stmts = append(stmts, stmt)
				} else {
					p.nextToken()
				}
			}
			cases = append(cases, &CaseClause{List: nil, Body: stmts})
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	return &SwitchStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Tag:      tag,
		Body:     cases,
	}
}

func (p *Parser) parseForStmt() *ForStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip for

	// Use parseIfCondition to stop at '{', preventing trailing closure ambiguity
	// This supports 'for x > y { ... }' without consuming the block as a closure.
	init := p.parseIfCondition()

	// Detect C-style for loop (from while->for substitution everywhere)
	// If next token is LBRACE, then 'init' is actually the condition, and 'inExpr' is nil.
	var inExpr Expr
	if p.peekToken.Type == LBRACE {
		// Condition loop: for condition { ... }
		// init is the condition.
		p.nextToken() // move to last token of expression (already there?)
		// Wait, parseExpression leaves curToken at last token. peekToken is LBRACE.
		// We need to match behavior of consuming tokens.
		// If we do nothing, parseBlockStmt expects curToken to be LBRACE?
		// No, parseBlockStmt expects curToken to be LBRACE.
		// Right now curToken is last token of expr.
		p.nextToken() // curToken becomes LBRACE.
	} else {
		// Consume 'in' if present
		if p.peekToken.Type == IN {
			p.nextToken()
			p.nextToken()
		} else if p.curToken.Type == IN {
			// Just in case current token is IN (unexpected)
			p.nextToken()
		}

		// Parse the collection expression
		if p.curToken.Type == LBRACKET {
			// This is an inline array literal for the range
			inExpr = p.parseArrayOrDictLiteral()
			p.nextToken()
		} else {
			// Pattern: for x in collection { body }
			inExpr = p.parseForInExpr()
			if p.peekToken.Type == LBRACE {
				p.nextToken()
			}
		}
	}

	body := p.parseBlockStmt()

	return &ForStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Init:     init,
		In:       inExpr,
		Body:     body,
	}
}

// parseIfCondition parses the condition expression in an if statement.
// This is a limited expression parser that stops at { instead of
// treating it as a trailing closure.
// For example: "if nesterov {" should parse "nesterov" as the condition,
// not as a function call with trailing closure.
func (p *Parser) parseIfCondition() Expr {
	// We are entering a control flow condition. Trailing closures are not allowed
	// at the top level here (ambiguity with body block).
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = true
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	prefix := p.prefixParseFn(p.curToken.Type)
	if prefix == nil {
		return nil
	}
	leftExp := prefix()

	// Parse operators and selectors, but stop at { (which is the if body)
	for p.peekToken.Type != SEMICOLON && p.peekToken.Type != LBRACE {
		prec := p.peekPrecedence()
		if prec <= LOWEST {
			break
		}
		// Skip trailing closure parsing - { is never a closure in if condition
		if p.peekToken.Type == LBRACE {
			break
		}
		infix := p.infixParseFn(p.peekToken.Type)
		if infix == nil {
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)
	}

	return leftExp
}

// parseForInExpr parses the collection expression in a for-in loop.
// This is a limited expression parser that stops at { instead of
// treating it as a trailing closure.
func (p *Parser) parseForInExpr() Expr {
	// We are entering a control flow condition (for x in expr { ... })
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = true
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	prefix := p.prefixParseFn(p.curToken.Type)
	if prefix == nil {
		return nil
	}
	leftExp := prefix()

	// Parse selectors and method calls, but stop at { (which is the loop body)
	for p.peekToken.Type != SEMICOLON && p.peekToken.Type != LBRACE {
		prec := p.peekPrecedence()
		if prec <= LOWEST {
			break
		}
		// Skip trailing closure parsing - { is never a closure in for-in context
		if p.peekToken.Type == LBRACE {
			break
		}
		infix := p.infixParseFn(p.peekToken.Type)
		if infix == nil {
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)
	}

	return leftExp
}

func (p *Parser) parseReturnStmt() *ReturnStmt {
	startPos := p.curToken.Pos
	p.nextToken() // skip return

	var results []Expr
	if p.curToken.Type != SEMICOLON && p.curToken.Type != RBRACE {
		results = append(results, p.parseExpression(LOWEST))
	}
	// consume last token of expression? parseExpression returns last token.
	// We need to consume it.
	if len(results) > 0 {
		p.nextToken()
	}

	return &ReturnStmt{
		BaseNode: BaseNode{StartPos: startPos},
		Results:  results,
	}
}

func (p *Parser) parseBlockStmt() *BlockStmt {
	startPos := p.curToken.Pos
	if p.curToken.Type != LBRACE {
		return nil
	}
	p.nextToken()

	var stmts []Stmt
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		stmt := p.parseStmt()
		if stmt != nil {
			stmts = append(stmts, stmt)
		} else {
			p.nextToken()
		}
	}
	if p.curToken.Type == RBRACE {
		p.nextToken()
	}

	return &BlockStmt{
		BaseNode: BaseNode{StartPos: startPos},
		List:     stmts,
	}
}

func (p *Parser) parseExprStmt() *ExprStmt {
	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return nil
	}

	// Advance to next statement delimiter
	if p.peekToken.Type == SEMICOLON || p.peekToken.Type == EOF {
		p.nextToken()
	}
	if p.peekToken.Type != EOF {
		p.nextToken()
	}

	return &ExprStmt{X: expr}
}

const (
	LOWEST      = iota
	ASSIGNMENT  // =
	TERNARY     // ? :
	RANGE       // ..< ...  (Swift range formation - lower than arithmetic)
	OR          // ||
	AND         // &&
	EQUALS      // ==
	LESSGREATER // > or <
	SUM         // +
	PRODUCT     // *
	POWER       // **
	PREFIX      // -X or !X
	CALL        // myFunction(X)
	SELECTOR    // .
)

// operatorPrecedence returns the precedence for an operator literal.
// Standard mathematical precedence (highest to lowest):
// - * / % (PRODUCT)
// - + - (SUM)
// - < > <= >= (LESSGREATER)
// - == != (EQUALS)
// - && (AND)
// - || (OR)
// - ..< ... (RANGE) - lowest among binary operators in Swift
func operatorPrecedence(op string) int {
	switch op {
	case "*", "/", "%":
		return PRODUCT
	case "+", "-":
		return SUM
	case "<", ">", "<=", ">=":
		return LESSGREATER
	case "==", "!=":
		return EQUALS
	case "&&":
		return AND
	case "||":
		return OR
	case "**":
		return POWER
	case "..<", "...":
		return RANGE
	default:
		return SUM // fallback for unknown operators
	}
}

func (p *Parser) peekPrecedence() int {
	if p.peekToken.Type == ASSIGN {
		return ASSIGNMENT
	}
	if p.peekToken.Type == OP {
		return operatorPrecedence(p.peekToken.Literal)
	}
	if p.peekToken.Type == IS {
		return EQUALS // 'is' has same precedence as equality checks
	}
	if p.peekToken.Type == AS {
		return EQUALS // 'as' has same precedence as equality checks
	}
	if p.peekToken.Type == DOT {
		return SELECTOR
	}
	if p.peekToken.Type == BANG {
		return SELECTOR // postfix ! has same precedence as selectors
	}
	if p, ok := precedence[p.peekToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) curPrecedence() int {
	if p.curToken.Type == ASSIGN {
		return ASSIGNMENT
	}
	if p.curToken.Type == OP {
		return operatorPrecedence(p.curToken.Literal)
	}
	if p.curToken.Type == IS {
		return EQUALS // 'is' has same precedence as equality checks
	}
	if p.curToken.Type == AS {
		return EQUALS // 'as' has same precedence as equality checks
	}
	if p.curToken.Type == DOT {
		return SELECTOR
	}
	if p, ok := precedence[p.curToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) parseExpression(precedence int) Expr {
	prefix := p.prefixParseFn(p.curToken.Type)
	if prefix == nil {
		return nil
	}
	leftExp := prefix()

	for p.peekToken.Type != SEMICOLON && precedence < p.peekPrecedence() {
		// Ambiguity check for trailing closure in control flow
		if p.peekToken.Type == LBRACE {
			// If we are in a control flow condition (if x { ... }), { starts the body
			// unless explicitly grouped via parens (handled by resets in parseGroupedExpression)
			if p.inControlFlowCondition {
				break
			}
			// Standard check: trailing closure only applies to things that look callable
			if !looksCallable(leftExp) {
				break
			}
		}

		infix := p.infixParseFn(p.peekToken.Type)
		if infix == nil {
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)

		// Special case: unbounded range operators (0... or 0..<) followed by comma
		// In array indexing like a[0..., .stride(by: 2)], the comma separates indices.
		// After parsing "0..." (BinaryExpr with nil Right), if curToken is COMMA,
		// stop here so parseIndexExpression can handle the comma as a separator.
		if be, ok := leftExp.(*BinaryExpr); ok && be.Right == nil {
			if be.Op == "..." || be.Op == "..<" {
				if p.curToken.Type == COMMA {
					break
				}
			}
		}
	}

	return leftExp
}

func looksCallable(e Expr) bool {
	switch e.(type) {
	case *Identifier, *SelectorExpr, *CallExpr, *ParenExpr, *IndexExpr:
		return true
	case *MapType, *SliceType:
		// Swift allows Type() syntax for initializers, e.g., [String: String]()
		return true
	default:
		return false
	}
}

func (p *Parser) prefixParseFn(t TokenType) func() Expr {
	switch t {
	case IDENT:
		return p.parseIdentifierOrGenericType
	case INT:
		return func() Expr { return &BasicLit{Kind: "INT", Value: p.curToken.Literal} }
	case FLOAT:
		return func() Expr { return &BasicLit{Kind: "FLOAT", Value: p.curToken.Literal} }
	case STRING:
		return func() Expr { return &BasicLit{Kind: "STRING", Value: p.curToken.Literal} }
	case LBRACE:
		return p.parseClosure
	case IF:
		return func() Expr { return p.parseIfExpression() }
	case LBRACKET:
		return p.parseArrayOrDictLiteral
	case LPAREN:
		return p.parseGroupedExpression
	case DOT:
		return p.parseImplicitMemberExpression
	case OP, BANG:
		return p.parsePrefixExpression
	case TRY:
		return p.parseTryExpression
	case AWAIT:
		return p.parseAwaitExpression
	}
	return nil
}

func (p *Parser) infixParseFn(t TokenType) func(Expr) Expr {
	switch t {
	case ASSIGN:
		return p.parseInfixExpression
	case OP:
		return p.parseInfixExpression
	case IS:
		return p.parseIsExpression
	case AS:
		return p.parseAsExpression
	case LPAREN:
		return p.parseCallExpression
	case LBRACE:
		return p.parseTrailingClosureExpression
	case LBRACKET:
		return p.parseIndexExpression
	case DOT:
		return p.parseSelectorExpression
	case BANG:
		return p.parsePostfixBang
	case QUESTION:
		return p.parseQuestionExpression
	}
	return nil
}

// parsePostfixBang handles Swift's postfix force-unwrap operator: x!
// In Go translation, we typically remove the ! since MustGet/Must* methods already panic on error
func (p *Parser) parsePostfixBang(left Expr) Expr {
	// Just consume the ! and return the expression unchanged
	// The force-unwrap is handled by using Must* methods in translation
	return left
}

// parseIsExpression handles Swift's type check operator: x is SomeType
// Returns a BinaryExpr with Op="is"
func (p *Parser) parseIsExpression(left Expr) Expr {
	// curToken is 'is'
	p.nextToken() // move to type name
	right := &Identifier{Name: p.curToken.Literal}
	return &BinaryExpr{Left: left, Op: "is", Right: right}
}

// parseAsExpression handles Swift's type cast operators: x as Type, x as? Type, x as! Type
// Returns a TypeCastExpr.
func (p *Parser) parseAsExpression(left Expr) Expr {
	// curToken is 'as'
	kind := "as"
	p.nextToken() // move past 'as'

	// Check for as? or as!
	if p.curToken.Type == QUESTION {
		kind = "as?"
		p.nextToken()
	} else if p.curToken.Type == BANG {
		kind = "as!"
		p.nextToken()
	}

	// Check for "any Protocol" pattern (e.g., "as! any LLMModel")
	anyProto := false
	if p.curToken.Type == IDENT && p.curToken.Literal == "any" {
		anyProto = true
		p.nextToken() // move past 'any'
	}

	// Parse the target type
	typeName := p.curToken.Literal
	return &TypeCastExpr{
		X:        left,
		Type:     &Identifier{Name: typeName},
		Kind:     kind,
		AnyProto: anyProto,
	}
}

func (p *Parser) parseSelectorExpression(left Expr) Expr {
	p.nextToken() // skip .
	name := p.curToken.Literal
	sel := &Identifier{Name: name}
	return &SelectorExpr{X: left, Sel: sel}
}

func (p *Parser) parseQuestionExpression(left Expr) Expr {
	// Check for optional chaining: left?.right
	// p.curToken is QUESTION
	if p.peekToken.Type == DOT {
		p.nextToken() // move to .
		p.nextToken() // skip .
		name := p.curToken.Literal
		sel := &Identifier{Name: name}
		return &OptionalChainingExpr{X: left, Sel: sel}
	}

	// Ternary expression: left ? then : else
	p.nextToken() // skip ?
	thenExpr := p.parseExpression(LOWEST)

	if p.peekToken.Type == COLON {
		p.nextToken() // move to :
		p.nextToken() // skip :
		elseExpr := p.parseExpression(LOWEST)
		return &TernaryExpr{Cond: left, Then: thenExpr, Else: elseExpr}
	}

	return left // Unexpected? missing check
}

func (p *Parser) parseImplicitMemberExpression() Expr {
	p.nextToken() // skip .
	name := p.curToken.Literal
	sel := &Identifier{Name: name}
	return &SelectorExpr{X: nil, Sel: sel}
}

func (p *Parser) parsePrefixExpression() Expr {
	op := p.curToken.Literal
	p.nextToken()
	right := p.parseExpression(PREFIX)
	return &UnaryExpr{Op: op, X: right}
}

// parseIdentifierOrGenericType parses an identifier, checking if it's followed by
// generic type parameters: TypeName<T1, T2>. If so, returns a TypeExpr with generics.
// Otherwise returns a simple Identifier.
func (p *Parser) parseIdentifierOrGenericType() Expr {
	name := p.curToken.Literal

	// Check if this looks like a generic type: TypeName<...>
	// Heuristic: starts with uppercase letter and followed by <
	if len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z' && p.peekToken.Type == OP && p.peekToken.Literal == "<" {
		// Try to parse as generic type
		p.nextToken() // move to <
		p.nextToken() // move past <

		var generics []Expr
		depth := 1
		for depth > 0 && p.curToken.Type != EOF {
			// Parse type parameter
			if p.curToken.Type == IDENT {
				generics = append(generics, &Identifier{Name: p.curToken.Literal})
				p.nextToken()
			}

			// Handle comma between type params
			if p.curToken.Type == COMMA {
				p.nextToken()
				continue
			}

			// Handle closing >
			if p.curToken.Type == OP && p.curToken.Literal == ">" {
				depth--
				if depth == 0 {
					// Successfully parsed generic type
					// Don't advance past > - let the Pratt parser handle what comes next
					return &TypeExpr{
						Name:     name,
						Generics: generics,
					}
				}
			}

			// Handle nested <
			if p.curToken.Type == OP && p.curToken.Literal == "<" {
				depth++
				p.nextToken()
				continue
			}

			// Unexpected token - this might not be generic syntax
			break
		}

		// Failed to parse as generic - return as identifier
		// Note: we've consumed tokens, so this isn't perfect, but the common case works
		return &Identifier{Name: name}
	}

	return &Identifier{Name: name}
}

// parseTryExpression parses Swift try/try?/try! expressions.
// Swift: let x = try someThrowingFunc()
// Transforms to TryExpr wrapping the inner expression.
func (p *Parser) parseTryExpression() Expr {
	p.nextToken() // skip "try"

	// Handle try? and try! variants (optional try and forced try)
	// For now, treat them the same as regular try
	if p.curToken.Type == QUESTION || p.curToken.Type == BANG {
		p.nextToken()
	}

	// Parse the expression being tried
	x := p.parseExpression(LOWEST)
	return &TryExpr{X: x}
}

func (p *Parser) parseInfixExpression(left Expr) Expr {
	op := p.curToken.Literal
	precedence := p.curPrecedence() // Save precedence BEFORE advancing
	p.nextToken()
	right := p.parseExpression(precedence) // Use saved precedence
	return &BinaryExpr{Left: left, Op: op, Right: right}
}

func (p *Parser) parseCallExpression(function Expr) Expr {
	p.nextToken() // skip (

	// Check for method reference: Type.method(label:) or Type.method(label1:, label2:)
	// This is when we have only labels with colons, no values
	// Use peekPeekToken to check without consuming tokens: if pattern is IDENT : ) or IDENT : ,
	// then it's a method ref, otherwise it's a regular labeled argument
	if p.curToken.Type == IDENT && p.peekToken.Type == COLON && (p.peekPeekToken.Type == RPAREN || p.peekPeekToken.Type == COMMA) {
		labels, isMethodRef := p.parseMethodRefLabels()
		if isMethodRef {
			// curToken should now be on )
			return &MethodRefExpr{Method: function, Labels: labels}
		}
		// parseMethodRefLabels returned false - this shouldn't happen since we checked lookahead
		// but fall through to regular call parsing just in case
	}

	args := p.parseCallArguments()
	// After parseCallArguments, curToken is on )
	// In the Pratt parser model, we should leave curToken on the last token of what we parsed
	// So curToken should stay on )
	return &CallExpr{Fun: function, Args: args}
}

// parseMethodRefLabels parses method reference labels: (label:) or (label1:, label2:)
// Returns the labels and whether this is actually a method reference
func (p *Parser) parseMethodRefLabels() ([]string, bool) {
	var labels []string

	// Parse first label
	if p.curToken.Type != IDENT {
		return nil, false
	}
	label := p.curToken.Literal
	p.nextToken() // move to colon

	if p.curToken.Type != COLON {
		return nil, false
	}
	p.nextToken() // skip colon

	// Check what follows: if ), or comma then it's a method ref label
	if p.curToken.Type == RPAREN {
		// Single label method ref: method(label:)
		return []string{label}, true
	} else if p.curToken.Type == COMMA {
		// Multiple labels: method(label1:, label2:)
		labels = append(labels, label)

		for p.curToken.Type == COMMA {
			p.nextToken() // skip comma
			if p.curToken.Type != IDENT {
				return nil, false
			}
			label := p.curToken.Literal
			p.nextToken() // move to colon

			if p.curToken.Type != COLON {
				return nil, false
			}
			p.nextToken() // skip colon

			labels = append(labels, label)

			// Check what follows
			if p.curToken.Type == RPAREN {
				return labels, true
			}
			// Continue if comma
		}
		return nil, false
	}

	// Not a method ref - has a value after colon
	return nil, false
}

func (p *Parser) parseIndexExpression(left Expr) Expr {
	// Inside index expression, control flow ambiguity is resolved
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = false
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	p.nextToken() // skip [
	var indices []Expr
	if p.curToken.Type != RBRACKET {
		// Check for labeled subscript: x[label: value] or x[label1: v1, label2: v2, ...]
		if p.curToken.Type == IDENT && p.peekToken.Type == COLON {
			// Parse first labeled argument
			var labeledArgs []CallArg
			label := p.curToken.Literal
			p.nextToken() // skip label
			p.nextToken() // skip colon
			value := p.parseExpression(LOWEST)
			labeledArgs = append(labeledArgs, CallArg{Label: label, Value: value})

			// Check for more labeled arguments
			for p.curToken.Type == COMMA || p.peekToken.Type == COMMA {
				if p.curToken.Type == COMMA {
					p.nextToken() // skip comma
				} else {
					p.nextToken() // move to comma
					p.nextToken() // skip comma
				}
				// Parse next labeled argument
				if p.curToken.Type == IDENT && p.peekToken.Type == COLON {
					label := p.curToken.Literal
					p.nextToken() // skip label
					p.nextToken() // skip colon
					value := p.parseExpression(LOWEST)
					labeledArgs = append(labeledArgs, CallArg{Label: label, Value: value})
				} else {
					break
				}
			}

			if p.peekToken.Type == RBRACKET {
				p.nextToken()
			}

			// Return single-arg or multi-arg version
			if len(labeledArgs) == 1 {
				return &LabeledIndexExpr{X: left, Label: labeledArgs[0].Label, Value: labeledArgs[0].Value}
			}
			return &MultiLabeledIndexExpr{X: left, Args: labeledArgs}
		}
		indices = append(indices, p.parseExpression(LOWEST))
		// Handle comma-separated indices. Check both curToken and peekToken for COMMA
		// because expressions like "0..." (unbounded range) leave curToken on COMMA
		for p.curToken.Type == COMMA || p.peekToken.Type == COMMA {
			if p.curToken.Type != COMMA {
				p.nextToken() // Move to comma
			}
			p.nextToken() // Skip comma

			// Check for labeled argument after positional: a[1, axis: -1]
			if p.curToken.Type == IDENT && p.peekToken.Type == COLON {
				// We have mixed positional + labeled subscript
				// Parse remaining labeled arguments
				var labeledArgs []CallArg
				// First add positional indices as unlabeled args
				for _, idx := range indices {
					labeledArgs = append(labeledArgs, CallArg{Label: "", Value: idx})
				}
				// Parse labeled arguments
				for {
					if p.curToken.Type == IDENT && p.peekToken.Type == COLON {
						label := p.curToken.Literal
						p.nextToken() // skip label
						p.nextToken() // skip colon
						value := p.parseExpression(LOWEST)
						labeledArgs = append(labeledArgs, CallArg{Label: label, Value: value})
					} else {
						break
					}
					// Check for more arguments
					if p.curToken.Type != COMMA && p.peekToken.Type != COMMA {
						break
					}
					if p.curToken.Type == COMMA {
						p.nextToken() // skip comma
					} else {
						p.nextToken() // move to comma
						p.nextToken() // skip comma
					}
				}
				if p.peekToken.Type == RBRACKET {
					p.nextToken()
				}
				return &MultiLabeledIndexExpr{X: left, Args: labeledArgs}
			}

			indices = append(indices, p.parseExpression(LOWEST))
		}
	}
	if p.peekToken.Type == RBRACKET {
		p.nextToken()
	}
	return &IndexExpr{X: left, Indices: indices}
}

func (p *Parser) parseTrailingClosureExpression(function Expr) Expr {
	// function { ... }
	closure := p.parseClosure()
	// Convert to call with closure arg
	if call, ok := function.(*CallExpr); ok {
		call.Args = append(call.Args, CallArg{Value: closure})
		return call
	}
	return &CallExpr{Fun: function, Args: []CallArg{{Value: closure}}}
}

func (p *Parser) parseCallArguments() []CallArg {
	// Inside function arguments, control flow ambiguity is resolved
	// e.g., if foo(bar { ... }) { ... } - inner { is trailing closure
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = false
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	var args []CallArg
	if p.curToken.Type == RPAREN {
		// Empty args - leave curToken on ) for proper method chaining
		return args
	}

	args = append(args, p.parseArgument())

	// After parsing an argument, curToken is on the last token of the argument
	// We need to check if the NEXT token (curToken after advancing) is a comma
	for p.curToken.Type == COMMA || p.peekToken.Type == COMMA {
		if p.curToken.Type != COMMA {
			p.nextToken() // Move to comma
		}
		// Check for trailing comma before ) (Swift allows func(a, b,))
		if p.peekToken.Type == RPAREN {
			break
		}
		p.nextToken() // Skip comma
		args = append(args, p.parseArgument())
	}
	// Move to the closing paren (but don't advance past it)
	// For nested calls like all(isNaN(x)), after parsing isNaN(x) curToken is on
	// the inner ), but we need to advance to the outer ) for the current call.
	if p.peekToken.Type == RPAREN {
		p.nextToken()
	}
	return args
}

func (p *Parser) parseArgument() CallArg {
	if p.curToken.Type == IDENT && p.peekToken.Type == COLON {
		label := p.curToken.Literal
		p.nextToken()
		p.nextToken() // skip colon
		val := p.parseExpression(LOWEST)
		return CallArg{Label: label, Value: val}
	}
	val := p.parseExpression(LOWEST)
	return CallArg{Value: val}
}

func (p *Parser) parseGroupedExpression() Expr {
	// Inside parens, control flow ambiguity is resolved
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = false
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	p.nextToken()
	exp := p.parseExpression(LOWEST)

	// Check for tuple: (a, b, c) - multiple comma-separated values
	if p.peekToken.Type == COMMA {
		// This is a tuple - collect all elements into an ArrayLit
		// Swift tuples (a, b, c) become Go slices []T{a, b, c}
		elements := []Expr{exp}
		for p.peekToken.Type == COMMA {
			p.nextToken() // move to comma
			// Check for trailing comma before ) (Swift allows (a, b,))
			if p.peekToken.Type == RPAREN {
				break
			}
			p.nextToken() // skip comma
			elements = append(elements, p.parseExpression(LOWEST))
		}
		if p.peekToken.Type == RPAREN {
			p.nextToken()
		}
		return &ArrayLit{Elements: elements}
	}

	if p.peekToken.Type == RPAREN {
		p.nextToken()
	}
	return &ParenExpr{X: exp}
}

func (p *Parser) parseClosure() Expr {
	bodyStartPos := p.curToken.Pos
	p.nextToken() // skip opening {

	var params []FuncParam

	// Check for typed closure parameters: { (a: Int, b: Int) in ... }
	if p.curToken.Type == LPAREN {
		p.nextToken() // skip (

		for p.curToken.Type != RPAREN && p.curToken.Type != EOF {
			if p.curToken.Type == IDENT {
				paramName := p.curToken.Literal
				paramType := "interface{}" // default
				p.nextToken()

				// Parse type annotation (: Type)
				if p.curToken.Type == COLON {
					p.nextToken() // skip :
					// Capture the type as string
					typeExpr := p.parseType()
					paramType = SwiftTypeToGoType(extractTypeStringFromExpr(typeExpr))
				}

				params = append(params, FuncParam{Name: paramName, Type: paramType})

				// Skip comma if present
				if p.curToken.Type == COMMA {
					p.nextToken()
				}
			} else {
				p.nextToken()
			}
		}

		if p.curToken.Type == RPAREN {
			p.nextToken() // skip )
		}

		// Now expect "in" keyword
		if p.curToken.Type == IN {
			p.nextToken() // skip "in"
		}
	} else if p.curToken.Type == IDENT {
		// Check for closure parameters: { x in ... } or { x, y in ... }
		// Look for pattern: IDENT [, IDENT]* IN
		// Look ahead to see if this is a parameter list ending with "in"
		firstIdent := p.curToken.Literal

		// Check if next token is IN keyword
		if p.peekToken.Type == IN {
			// Single parameter: { x in ... }
			params = append(params, FuncParam{Name: firstIdent, Type: "interface{}"})
			p.nextToken() // move to "in"
			p.nextToken() // skip "in"
		} else if p.peekToken.Type == COMMA {
			// Potentially multiple params: { x, y in ... }
			var potentialParams []FuncParam
			potentialParams = append(potentialParams, FuncParam{Name: firstIdent, Type: "interface{}"})
			p.nextToken() // move to comma

			for p.curToken.Type == COMMA {
				p.nextToken() // skip comma
				if p.curToken.Type == IDENT {
					potentialParams = append(potentialParams, FuncParam{Name: p.curToken.Literal, Type: "interface{}"})
					p.nextToken()
				} else {
					break
				}
			}

			// Check if we hit "in" keyword (IN token type)
			if p.curToken.Type == IN {
				params = potentialParams
				p.nextToken() // skip "in"
			}
			// If not "in", params stays empty and we continue parsing as statements
		}
		// If neither pattern matched, params stays empty
	}

	var stmts []Stmt
	for p.curToken.Type != RBRACE && p.curToken.Type != EOF {
		stmt := p.parseStmt()
		if stmt != nil {
			stmts = append(stmts, stmt)
		} else {
			p.nextToken()
		}
	}

	block := &BlockStmt{
		BaseNode: BaseNode{StartPos: bodyStartPos},
		List:     stmts,
	}

	// NOTE: Do NOT advance past } here!
	// The Pratt parser expects curToken to be on the last token of the parsed expression.
	// Advancing here would break statement boundary detection in parseExpression.

	return &ClosureExpr{
		BaseNode: BaseNode{StartPos: bodyStartPos},
		Params:   params,
		Body:     block,
	}
}

// extractTypeStringFromExpr converts a type expression to a string for function signatures
func extractTypeStringFromExpr(expr Expr) string {
	if expr == nil {
		return "interface{}"
	}
	switch t := expr.(type) {
	case *Identifier:
		return t.Name
	case *TypeExpr:
		if t.Optional {
			return extractTypeStringFromExpr(&Identifier{Name: t.Name}) + "?"
		}
		return t.Name
	case *MapType:
		keyType := extractTypeStringFromExpr(t.Key)
		valueType := extractTypeStringFromExpr(t.Value)
		return "[" + keyType + ": " + valueType + "]"
	case *SliceType:
		elemType := extractTypeStringFromExpr(t.Elem)
		return "[" + elemType + "]"
	default:
		return "interface{}"
	}
}

// skipType skips over a type annotation in the token stream.
// Handles simple types (Int, String) and generic types (Array<Int>)
func (p *Parser) skipType() {
	// Skip the type identifier
	if p.curToken.Type == IDENT {
		p.nextToken()
	}

	// Handle generic types: Type<Param>
	if p.curToken.Type == OP && p.curToken.Literal == "<" {
		depth := 1
		p.nextToken()
		for depth > 0 && p.curToken.Type != EOF {
			if p.curToken.Type == OP && p.curToken.Literal == "<" {
				depth++
			} else if p.curToken.Type == OP && p.curToken.Literal == ">" {
				depth--
			}
			p.nextToken()
		}
	}

	// Handle array types: [Type]
	if p.curToken.Type == LBRACKET {
		p.nextToken()
		p.skipType() // recursive for element type
		if p.curToken.Type == RBRACKET {
			p.nextToken()
		}
	}
}

func (p *Parser) parseArrayOrDictLiteral() Expr {
	// Inside array literal, ambiguity resolved
	wasInControlFlow := p.inControlFlowCondition
	p.inControlFlowCondition = false
	defer func() { p.inControlFlowCondition = wasInControlFlow }()

	if p.peekToken.Type == RBRACKET {
		p.nextToken()
		return &ArrayLit{}
	}

	if p.peekToken.Type == COLON {
		p.nextToken()
		p.nextToken()
		return &DictLit{}
	}

	p.nextToken()
	first := p.parseExpression(LOWEST)

	if p.peekToken.Type == COLON {
		p.nextToken()
		p.nextToken()
		val := p.parseExpression(LOWEST)

		keys := []Expr{first}
		values := []Expr{val}

		for p.peekToken.Type == COMMA {
			p.nextToken() // move to comma
			// Check for trailing comma before ] (Swift allows [a: 1, b: 2,])
			if p.peekToken.Type == RBRACKET {
				break
			}
			p.nextToken() // skip comma
			k := p.parseExpression(LOWEST)
			if p.peekToken.Type == COLON {
				p.nextToken() // eat :
			}
			p.nextToken()
			v := p.parseExpression(LOWEST)
			keys = append(keys, k)
			values = append(values, v)
		}

		if p.peekToken.Type == RBRACKET {
			p.nextToken()
		}
		return &DictLit{Keys: keys, Values: values}
	} else {
		elements := []Expr{first}
		for p.peekToken.Type == COMMA {
			p.nextToken() // move to comma
			// Check for trailing comma before ] (Swift allows [a, b,])
			if p.peekToken.Type == RBRACKET {
				break
			}
			p.nextToken() // skip comma
			elements = append(elements, p.parseExpression(LOWEST))
		}

		if p.peekToken.Type == RBRACKET {
			p.nextToken()
		}
		return &ArrayLit{Elements: elements}
	}
}

// NewFileParser creates a Parser with ExtLexer for parsing Swift source files.
// This provides full file-level keyword support (public, struct, protocol, etc.)
// Use parser.ParseFile() to get organized declarations.
func NewFileParser(input string) *Parser {
	return NewParser(NewExtLexer(input))
}

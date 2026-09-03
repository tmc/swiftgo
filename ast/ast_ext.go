package ast

// Extended AST nodes for file-level Swift parsing.
// These complement the body-level nodes in ast.go.

// File represents a parsed Swift source file.
type File struct {
	BaseNode
	Imports    []*ImportDecl
	Classes    []*ClassDecl
	Structs    []*StructDecl
	Enums      []*EnumDecl
	Protocols  []*ProtocolDecl
	Extensions []*ExtensionDecl
	Functions  []*FuncDecl
	Actors     []*ActorDecl // Swift actors (thread-safe types)
}

// StructDecl represents a Swift struct declaration.
// Example: public struct GemmaConfiguration: Codable, Sendable { ... }
type StructDecl struct {
	BaseNode
	Access   AccessLevel   // public, internal, private
	Name     *Identifier
	Conforms []*Identifier // Protocol conformances like Codable, Sendable
	Members  []Decl        // Properties and nested declarations
	Doc      string        // Documentation comment
}

func (n *StructDecl) declNode() {}

// EnumDecl represents a Swift enum declaration.
// Example: enum CodingKeys: String, CodingKey { case fieldName = "json_key" }
type EnumDecl struct {
	BaseNode
	Access   AccessLevel
	Name     *Identifier
	RawType  *Identifier   // e.g., String for CodingKeys
	Conforms []*Identifier // e.g., CodingKey
	Cases    []*EnumCase
	Members  []Decl
	Doc      string
}

func (n *EnumDecl) declNode() {}

// EnumCase represents a single enum case.
// Example: case fieldName = "json_key"
type EnumCase struct {
	BaseNode
	Name       *Identifier
	RawValue   Expr   // The associated raw value (e.g., string literal)
	Associated []Expr // For associated value enums (not used for CodingKeys)
}

func (n *EnumCase) declNode() {}

// ProtocolDecl represents a Swift protocol declaration.
// Example: public protocol KVCache: Evaluatable { ... }
type ProtocolDecl struct {
	BaseNode
	Access   AccessLevel   // public, internal, private
	Name     *Identifier
	Inherits []*Identifier // Protocol inheritance like Evaluatable
	Members  []Decl        // Method requirements, properties, etc.
	Doc      string        // Documentation comment
}

func (n *ProtocolDecl) declNode() {}

// ExtensionDecl represents a Swift extension.
type ExtensionDecl struct {
	BaseNode
	Type      *Identifier
	Protocols []string
	Members   []Decl
}

func (n *ExtensionDecl) declNode() {}

// PropertyDecl represents a stored or computed property.
type PropertyDecl struct {
	BaseNode
	Tok        string      // "let" or "var"
	Name       *Identifier
	Type       Expr        // Type annotation (may be nil if inferred)
	Default    Expr        // Default value (may be nil)
	IsComputed bool
	Getter     *BlockStmt  // For computed properties
	Setter     *BlockStmt  // For computed properties with setter
	Access     AccessLevel // public, private, etc.
	Doc        string      // Documentation comment
}

func (n *PropertyDecl) declNode() {}

//go:generate go run golang.org/x/tools/cmd/stringer@latest -type=AccessLevel

// AccessLevel represents Swift access modifiers.
type AccessLevel int

const (
	AccessDefault AccessLevel = iota
	AccessPublic
	AccessPrivate
	AccessInternal
	AccessFilePrivate
	AccessOpen
)

// FuncParamDecl represents a function parameter declaration.
type FuncParamDecl struct {
	BaseNode
	ExternalName string // External label (may be "_" for no label)
	InternalName string // Internal parameter name
	Type         Expr   // Parameter type
	Default      Expr   // Default value (may be nil)
	IsVariadic   bool   // ... parameter
}

// FullFuncDecl extends FuncDecl with full signature information.
// This is used for file-level function parsing where we need the full signature.
type FullFuncDecl struct {
	BaseNode
	Name       *Identifier
	Params     []*FuncParamDecl
	ReturnType Expr
	Body       *BlockStmt
	Access     AccessLevel
	IsOverride bool
	IsStatic   bool
	IsMutating bool
	Throws     bool // Added: True if function can throw errors
	Doc        string // Documentation comment
}

func (n *FullFuncDecl) declNode() {}

// InitDecl represents a Swift initializer.
type InitDecl struct {
	BaseNode
	Params        []*FuncParamDecl
	Body          *BlockStmt
	Access        AccessLevel
	IsConvenience bool
	IsRequired    bool
	IsFailable    bool // init? or init!
	Doc           string
}

func (n *InitDecl) declNode() {}

// TypeExpr represents a type expression (for type annotations).
type TypeExpr struct {
	BaseNode
	Name     string   // Base type name
	Generics []Expr   // Generic parameters: Array<T> -> ["T"]
	Optional bool     // T?
	Array    bool     // [T]
	Dict     bool     // [K: V]
	KeyType  Expr     // For dict types
	ValType  Expr     // For dict/array types
}

func (n *TypeExpr) exprNode() {}

// GenericParam represents a generic type parameter.
type GenericParam struct {
	BaseNode
	Name       *Identifier
	Constraint Expr // Type constraint (may be nil)
}

// ActorDecl represents a Swift actor declaration.
// Actors provide thread-safe access to their mutable state.
// In Go translation, actors become structs with a sync.Mutex.
// Example: public actor ModelContainer { ... }
type ActorDecl struct {
	BaseNode
	Access   AccessLevel   // public, internal, private
	Name     *Identifier
	Conforms []*Identifier // Protocol conformances
	Members  []Decl        // Properties, functions, etc.
	Doc      string        // Documentation comment
}

func (n *ActorDecl) declNode() {}

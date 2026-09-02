package ast

import "strings"

// Node is the base interface for all AST nodes.
type Node interface {
	Pos() int
	End() int
}

// Stmt is the interface for statement nodes.
type Stmt interface {
	Node
	stmtNode()
}

// Expr is the interface for expression nodes.
type Expr interface {
	Node
	exprNode()
}

// Decl is the interface for declaration nodes.
type Decl interface {
	Node
	declNode()
}

// BaseNode provides common position fields.
type BaseNode struct {
	StartPos int
	EndPos   int
}

func (n *BaseNode) Pos() int { return n.StartPos }
func (n *BaseNode) End() int { return n.EndPos }

// --- Expressions ---

type Identifier struct {
	BaseNode
	Name string
}

func (n *Identifier) exprNode() {}

type BasicLit struct {
	BaseNode
	Kind  string // INT, STRING, FLOAT, BOOL
	Value string
}

func (n *BasicLit) exprNode() {}

type ArrayLit struct {
	BaseNode
	Elements []Expr
}

func (n *ArrayLit) exprNode() {}

// TypedArrayLit represents a typed array literal like []int32{1, 2, 3}
type TypedArrayLit struct {
	BaseNode
	Type     string // Go element type: "int32", "float32", etc.
	Elements []Expr
}

func (n *TypedArrayLit) exprNode() {}

// FixedArrayLit represents a fixed-size array literal like [2]int{1, 2}
type FixedArrayLit struct {
	BaseNode
	Size     int    // Array size (e.g., 2 for [2]int)
	Type     string // Element type: "int", "float32", etc.
	Elements []Expr
}

func (n *FixedArrayLit) exprNode() {}

type DictLit struct {
	BaseNode
	Keys   []Expr
	Values []Expr
}

func (n *DictLit) exprNode() {}

// CompositeLit represents a Go composite literal like Type{field: value, ...}
type CompositeLit struct {
	BaseNode
	Type Expr   // The type (e.g., *Identifier{Name: "optimizer.Betas"})
	Elts []Expr // Elements (field values)
}

func (n *CompositeLit) exprNode() {}

type BinaryExpr struct {
	BaseNode
	Left  Expr
	Op    string
	Right Expr
}

func (n *BinaryExpr) exprNode() {}

type UnaryExpr struct {
	BaseNode
	Op string
	X  Expr
}

func (n *UnaryExpr) exprNode() {}

// TypeAssertExpr represents a Go type assertion: x.(type)
type TypeAssertExpr struct {
	BaseNode
	X    Expr // The expression being asserted
	Type Expr // The type being asserted (usually *Identifier)
}

func (n *TypeAssertExpr) exprNode() {}

// TypeCastExpr represents a Swift type cast: x as Type, x as? Type, x as! Type
type TypeCastExpr struct {
	BaseNode
	X        Expr   // The expression being cast
	Type     Expr   // The target type (usually *Identifier)
	Kind     string // "as", "as?", or "as!"
	AnyProto bool   // true if cast is to "any Protocol" (e.g., "as! any LLMModel")
}

func (n *TypeCastExpr) exprNode() {}

type SelectorExpr struct {
	BaseNode
	X   Expr
	Sel *Identifier
}

func (n *SelectorExpr) exprNode() {}

type IndexExpr struct {
	BaseNode
	X       Expr
	Indices []Expr
}

func (n *IndexExpr) exprNode() {}

// LabeledIndexExpr represents a Swift subscript with a labeled argument: x[label: value]
// This is used for patterns like result[unwrapping: "a"] or dict[key: "k"]
type LabeledIndexExpr struct {
	BaseNode
	X     Expr   // The base expression (e.g., result)
	Label string // The argument label (e.g., "unwrapping")
	Value Expr   // The value expression (e.g., "a")
}

func (n *LabeledIndexExpr) exprNode() {}

// MultiLabeledIndexExpr represents a Swift subscript with multiple labeled arguments:
// x[stride: -1, axis: 0] or x[from: K, stride: N, axis: M]
type MultiLabeledIndexExpr struct {
	BaseNode
	X    Expr      // The base expression
	Args []CallArg // Labeled arguments (reusing CallArg which has Label and Value)
}

func (n *MultiLabeledIndexExpr) exprNode() {}

// SliceIndexExpr represents bracket notation indexing for Go slices (not MLX arrays).
// This is used when we know the base expression returns a slice (like MustSplit).
// Unlike IndexExpr which generates a.MustIndex(i), this generates a[i].
type SliceIndexExpr struct {
	BaseNode
	X     Expr
	Index Expr
}

func (n *SliceIndexExpr) exprNode() {}

// GenericInstExpr represents a Go generic type instantiation: Type[T] or func[T]
// This generates bracket notation for type parameters, not method calls.
// Example: mlx.ToSlice[float32](z)
type GenericInstExpr struct {
	BaseNode
	X        Expr   // The base expression (e.g., mlx.ToSlice)
	TypeArgs []Expr // The type arguments (e.g., [float32])
}

func (n *GenericInstExpr) exprNode() {}

// CallArg represents a labeled argument: name: value
type CallArg struct {
	Label    string // Empty if no label
	Value    Expr
	Comment  string // Optional trailing comment
	Newline  bool   // If true, put this arg on its own line
	Variadic bool   // If true, append "..." to the argument (for variadic calls)
}

type CallExpr struct {
	BaseNode
	Fun  Expr
	Args []CallArg
}

func (n *CallExpr) exprNode() {}

// MethodRefExpr represents a Swift method reference with parameter labels only.
// Example: LoRAContainer.from(directory:) - references the method without calling it
type MethodRefExpr struct {
	BaseNode
	Method Expr     // The method being referenced (e.g., SelectorExpr for Type.method)
	Labels []string // Parameter labels (e.g., ["directory"])
}

func (n *MethodRefExpr) exprNode() {}

type ParenExpr struct {
	BaseNode
	X Expr
}

func (n *ParenExpr) exprNode() {}

type ClosureExpr struct {
	BaseNode
	Params     []FuncParam
	ReturnType string
	Body       *BlockStmt
}

func (n *ClosureExpr) exprNode() {}

type OptionalChainingExpr struct {
	BaseNode
	X   Expr
	Sel *Identifier
}

func (n *OptionalChainingExpr) exprNode() {}

type TernaryExpr struct {
	BaseNode
	Cond Expr
	Then Expr
	Else Expr
}

func (n *TernaryExpr) exprNode() {}

type IfExpr struct {
	BaseNode
	Cond Expr
	Then *BlockStmt
	Else Stmt // *IfExpr or *BlockStmt
}

func (n *IfExpr) exprNode() {}
func (n *IfExpr) stmtNode() {}

// --- Statements ---

type BlockStmt struct {
	BaseNode
	List []Stmt
}

func (n *BlockStmt) stmtNode() {}

type ExprStmt struct {
	BaseNode
	X Expr
}

func (n *ExprStmt) stmtNode() {}

type IfStmt struct {
	BaseNode
	Cond Expr
	Body *BlockStmt
	Else Stmt // *IfStmt or *BlockStmt
}

func (n *IfStmt) stmtNode() {}

// IfLetStmt represents Swift's if let optional binding
// Swift: if let x = expr { ... } else { ... }
// Go: if x := expr; x != nil { ... } else { ... }
type IfLetStmt struct {
	BaseNode
	Bindings []*IfLetBinding // One or more bindings (comma-separated in Swift)
	Body     *BlockStmt
	Else     Stmt // *IfStmt, *IfLetStmt, or *BlockStmt
}

func (n *IfLetStmt) stmtNode() {}

// IfLetBinding represents a single binding in an if let statement
// Swift: let x = expr or let x = expr as? Type
type IfLetBinding struct {
	BaseNode
	Name     *Identifier
	Value    Expr
	TypeCast *Identifier // Optional: for "as? Type" casts
}

// IfLetExpr is used as the Cond in IfStmt when parsing "if let" patterns.
// It holds the bindings so the generator can produce correct Go code.
type IfLetExpr struct {
	BaseNode
	Bindings   []*IfLetBinding
	Conditions []Expr // Additional conditions after bindings (comma-separated)
}

func (n *IfLetExpr) exprNode() {}

type GuardStmt struct {
	BaseNode
	Cond Expr
	Body *BlockStmt // The else block
}

func (n *GuardStmt) stmtNode() {}

type DeferStmt struct {
	BaseNode
	Body *BlockStmt
}

func (n *DeferStmt) stmtNode() {}

// GoStmt represents a go statement: go func() { ... }()
type GoStmt struct {
	BaseNode
	Call *CallExpr
}

func (n *GoStmt) stmtNode() {}

// FuncLit represents an anonymous function literal: func() { ... }
type FuncLit struct {
	BaseNode
	Params []*Identifier
	Body   *BlockStmt
}

func (n *FuncLit) exprNode() {}

// FuncParam represents a function parameter with name and type
type FuncParam struct {
	Name string
	Type string
}

// TypedFuncLit represents an anonymous function literal with typed parameters: func(i int) *mlx.Array { ... }
type TypedFuncLit struct {
	BaseNode
	Params     []FuncParam
	ReturnType string
	Body       *BlockStmt
}

func (n *TypedFuncLit) exprNode() {}

type ReturnStmt struct {
	BaseNode
	Results []Expr
}

func (n *ReturnStmt) stmtNode() {}

type CaseClause struct {
	BaseNode
	List []Expr // nil means default case
	Body []Stmt
}

type SwitchStmt struct {
	BaseNode
	Tag  Expr
	Body []*CaseClause
}

func (n *SwitchStmt) stmtNode() {}

type ForStmt struct {
	BaseNode
	Init Expr // Loop variable
	In   Expr // Range/Collection
	Body *BlockStmt
}

func (n *ForStmt) stmtNode() {}

// TryCatchStmt represents Swift do { try ... } catch { ... } blocks.
// In Go translation, we convert this to error checking patterns.
type TryCatchStmt struct {
	BaseNode
	Body      *BlockStmt // The do { ... } block
	CatchBody *BlockStmt // The catch { ... } block
	ErrorVar  string     // Name for error variable (usually "err")
}

func (n *TryCatchStmt) stmtNode() {}

// TryExpr represents a Swift try expression (try someFunc()).
// This is used to mark expressions that can throw.
type TryExpr struct {
	BaseNode
	X Expr // The expression being tried
}

func (n *TryExpr) exprNode() {}

type DeclStmt struct {
	BaseNode
	Decl Decl
}

func (n *DeclStmt) stmtNode() {}

// --- Declarations ---

type FuncDecl struct {
	BaseNode
	Name       *Identifier
	Params     []FuncParam // Function parameters (name, type pairs)
	ReturnType string      // Return type (e.g., "[]*mlx.Array")
	Body       *BlockStmt
	Async      bool     // True if function is async
	Throws     bool     // True if function can throw errors
	Attributes []string // Swift attributes like @Sendable, @_optimize
}

func (n *FuncDecl) declNode() {}

type VarDecl struct {
	BaseNode
	Tok          string // let, var
	Name         *Identifier
	Type         Expr       // Identifier or OptionalType
	Value        Expr       // For stored properties: var x = value
	ComputedBody *BlockStmt // For computed properties: var x { body }
	Attributes   []string   // Swift attributes like @ModuleInfo
	IsPublic     bool       // True if declared with public access modifier
}

func (n *VarDecl) declNode() {}

// HasAttribute checks if the var declaration has a specific attribute.
// Attributes can be "AttrName" or "AttrName:key" format.
func (n *VarDecl) HasAttribute(name string) bool {
	for _, attr := range n.Attributes {
		// Check for exact match or prefix match with ":"
		if attr == name || strings.HasPrefix(attr, name+":") {
			return true
		}
	}
	return false
}

// GetAttributeKey returns the key value for an attribute if specified.
// For @ModuleInfo(key: "feed_forward"), returns "feed_forward".
// Returns empty string if attribute not found or has no key.
func (n *VarDecl) GetAttributeKey(name string) string {
	for _, attr := range n.Attributes {
		if strings.HasPrefix(attr, name+":") {
			return attr[len(name)+1:]
		}
	}
	return ""
}

// TupleVarDecl represents tuple destructuring: let (a, b) = expr
type TupleVarDecl struct {
	BaseNode
	Tok   string        // let, var
	Names []*Identifier // the destructured names
	Value Expr
}

func (n *TupleVarDecl) declNode() {}

type ImportDecl struct {
	BaseNode
	Module string
}

func (n *ImportDecl) declNode() {}

type ClassDecl struct {
	BaseNode
	Name    *Identifier
	Inherit *Identifier
	Members []Decl

	// Convenience fields for compatibility with old parser
	BaseClass     string      // Populated from Inherit.Name
	Documentation string      // Doc comments
	Properties    []*VarDecl  // Extracted from Members
	Functions     []*FuncDecl // Extracted from Members
	IsPrivate     bool        // true if declared with private/fileprivate
}

func (n *ClassDecl) declNode() {}

type OptionalType struct {
	BaseNode
	Type Expr
}

func (n *OptionalType) exprNode() {}

// SliceType represents a Swift array type like [MLXArray]
// which maps to Go slice type like []*mlx.Array
type SliceType struct {
	BaseNode
	Elem Expr // Element type (e.g., Identifier{Name: "MLXArray"})
}

func (n *SliceType) exprNode() {}

// FuncType represents a Swift function type like ([MLXArray]) -> [MLXArray]
// which maps to Go function type like func([]*mlx.Array) []*mlx.Array
type FuncType struct {
	BaseNode
	Params  []Expr // Parameter types
	Results []Expr // Return types (usually one, but could be tuple)
}

func (n *FuncType) exprNode() {}

// MapType represents a Swift dictionary type [Key: Value]
// which maps to Go map type map[keyType]valueType
type MapType struct {
	BaseNode
	Key   Expr // Key type (e.g., Identifier{Name: "String"})
	Value Expr // Value type (e.g., Identifier{Name: "MLXArray"})
}

func (n *MapType) exprNode() {}

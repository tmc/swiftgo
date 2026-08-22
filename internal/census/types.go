// Package census implements the M0 SwiftUI migration census of the frozen
// github.com/tmc/swiftui sibling commit. The census is inventory, not
// implementation: it names every exported root and overlay declaration, the
// build-tag variants, the examples, the feature taxonomy, the bridge
// dependencies, and the migration disposition of every row. No SwiftUI
// completion percentage may be published from this package before its gate
// passes, and the only percentage ever published is the ratio of implemented
// M0 manifest rows read back from disk, never an estimate.
//
// The manifest is generated from the committed tree at the frozen sibling
// commit (see FrozenCommit), materialized with git archive so that a dirty
// sibling worktree cannot change the numbers. Validation regenerates the
// manifest from the same frozen tree and requires it to equal the checked-in
// manifest byte for byte, then runs the semantic checks: every row classified
// exactly once, denominators non-zero and exact, every example referencing
// accounted capabilities, and no percentage published.
package census

// SchemaVersion is the manifest schema version. A schema change is a new
// manifest, never an edited expected number.
const SchemaVersion = 1

// FrozenCommit is the frozen tmc/swiftui sibling commit the M0 census is
// generated from, recorded when the sibling HEAD was at that commit. The
// manifest is a function of this commit's tree; a sibling worktree change
// does not change the census.
const FrozenCommit = "9360e261810c94a3fe196b27a26644eb4de00db5"

// Module is the sibling module the census inventories.
const Module = "github.com/tmc/swiftui"

// Disposition is the migration disposition of one census row. Every row maps
// to exactly one disposition; a generic row names the roadmap milestone that
// supplies the capability.
type Disposition string

const (
	// DispositionDirectNow is a capability the checked-in direct SwiftUI
	// package (swiftui/supported.gen.go) already exercises.
	DispositionDirectNow Disposition = "direct-now"
	// DispositionGeneric is a capability supplied by a named roadmap
	// generic milestone (B1-B4, D1-D2, T1-T3, C1-C2, A1-A2, G1-G2).
	DispositionGeneric Disposition = "generic"
	// DispositionGoAppKit is a capability implemented in Go against AppKit
	// with no Swift ABI in the product path.
	DispositionGoAppKit Disposition = "go-appkit"
	// DispositionUnresolved is a capability whose no-bridge realization is
	// an open experiment in roadmap section 10; it is published, never
	// silently dropped or approximated.
	DispositionUnresolved Disposition = "unresolved-experiment"
)

// Manifest is the machine-readable M0 census.
type Manifest struct {
	SchemaVersion int              `json:"schemaVersion"`
	FrozenCommit  string           `json:"frozenCommit"`
	Module        string           `json:"module"`
	Root          RootSection      `json:"root"`
	BuildTags     BuildTagSection  `json:"buildTags"`
	Examples      ExampleSection   `json:"examples"`
	FeatureGroups GroupSection     `json:"featureGroups"`
	Bridge        BridgeSection    `json:"bridge"`
	Overlays      []OverlaySection `json:"overlays"`
	// NoPercentage is true only while no SwiftUI completion percentage is
	// published. The gate refuses a manifest that claims otherwise.
	NoPercentage bool `json:"noPercentagePublished"`
}

// RootSection is the root package census: every exported package-level
// declaration in the sibling root package, exactly once.
type RootSection struct {
	Denominator int    `json:"denominator"`
	Aliases     int    `json:"aliases"`
	Decls       []Decl `json:"decls"`
}

// Decl is one exported package-level declaration. Kind is func, type, var, or
// const. Group and Disposition come from the checked-in classification
// policy; a generic row names the roadmap milestone supplying it.
type Decl struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	File        string `json:"file"`
	Group       string `json:"group"`
	Disposition string `json:"disposition"`
	Milestone   string `json:"milestone,omitempty"`
}

// BuildTagSection lists every tagged Go file in the frozen tree and its exact
// build constraint. These are the platform variants: excluding any of them
// from the darwin build changes the census.
type BuildTagSection struct {
	Denominator int          `json:"denominator"`
	Files       []TaggedFile `json:"files"`
}

// TaggedFile is one tagged Go file.
type TaggedFile struct {
	Path       string `json:"path"`
	Constraint string `json:"constraint"`
}

// ExampleSection lists every example directory and, per example, the swiftui
// module packages it imports and the accounted capabilities it references.
// The gate requires every example to reference accounted capabilities.
type ExampleSection struct {
	Denominator int       `json:"denominator"`
	Entries     []Example `json:"entries"`
}

// Example is one example directory. Capabilities are qualified names such as
// root.Text or overlay.charts.Chart. Group, Disposition, and Milestone are
// derived from the referenced capabilities (see deriveExample).
type Example struct {
	Dir          string   `json:"dir"`
	Files        []string `json:"files"`
	BuildTag     string   `json:"buildTag,omitempty"`
	Packages     []string `json:"packages"`
	Capabilities []string `json:"capabilities"`
	Group        string   `json:"group"`
	Disposition  string   `json:"disposition"`
	Milestone    string   `json:"milestone,omitempty"`
}

// GroupSection is the feature taxonomy: every group, its row count, and its
// disposition. A group's rows all share the group disposition unless an exact
// row override exists.
type GroupSection struct {
	Denominator int            `json:"denominator"`
	Groups      []FeatureGroup `json:"groups"`
}

// FeatureGroup is one feature group in the taxonomy.
type FeatureGroup struct {
	Name        string `json:"name"`
	Count       int    `json:"count"`
	Disposition string `json:"disposition"`
	Milestone   string `json:"milestone,omitempty"`
	// Dependency names the roadmap consumers or sibling capabilities the
	// group's rows compose with, for the milestone that consumes the census.
	Dependency string `json:"dependency,omitempty"`
}

// BridgeSection is the bridge dependency inventory: embedded dylibs, Swift
// source files, @_cdecl declarations, Swift package modules, and the
// framework each module binds and whether that framework is a Swift or an
// Objective-C framework.
type BridgeSection struct {
	Dylibs       int                `json:"dylibs"`
	DylibPaths   []string           `json:"dylibPaths"`
	SwiftFiles   int                `json:"swiftFiles"`
	CdeclDecls   int                `json:"cdeclDeclarations"`
	SwiftModules int                `json:"swiftModules"`
	Frameworks   []FrameworkBinding `json:"frameworks"`
}

// FrameworkBinding records the Swift package module that bridges one sibling
// module, the framework it imports, the framework's language, the embedded
// dylib path (empty when the module vendors no dylib), and the number of
// @_cdecl declarations in that module's Swift sources.
type FrameworkBinding struct {
	Module  string   `json:"module"`
	Imports []string `json:"imports"`
	Kind    string   `json:"kind"` // swift or objc
	Dylib   string   `json:"dylib,omitempty"`
	Cdecls  int      `json:"cdecls"`
}

// OverlaySection is one overlay package's census. Every overlay is a separate
// denominator; none is folded into the root count.
type OverlaySection struct {
	Name        string `json:"name"`
	Denominator int    `json:"denominator"`
	Aliases     int    `json:"aliases"`
	HasBridge   bool   `json:"hasBridge"`
	BridgeDylib string `json:"bridgeDylib,omitempty"`
	Group       string `json:"group"`
	Decls       []Decl `json:"decls"`
}

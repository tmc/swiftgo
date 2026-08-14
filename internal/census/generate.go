package census

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Generate produces the M0 census manifest from the committed tree at root.
// Generation fails on any unclassified exported name, any duplicate exported
// declaration, or any example that references an unaccounted capability, so a
// manifest that exists is complete by construction.
func Generate(root string, policy Policy) (*Manifest, error) {
	censusPackages := map[string]bool{".": true}
	for dir := range policy.PackageGroups {
		censusPackages[dir] = true
	}
	t, err := scanTree(root, censusPackages)
	if err != nil {
		return nil, err
	}
	rowOf := map[string]declRow{}
	classify := func(dir, name string) (Decl, error) {
		group, disp, milestone, err := policy.classify(dir, name)
		if err != nil {
			return Decl{}, err
		}
		q := qualified(dir, name)
		rowOf[q] = declRow{group: group, disposition: disp, milestone: milestone}
		return Decl{Name: name, Group: group, Disposition: string(disp), Milestone: milestone}, nil
	}

	// Coverage pre-pass: every exported name must classify before any row is
	// emitted, and the error names every unclassified name at once.
	var missing []string
	for dir, decls := range t.decls {
		for _, d := range decls {
			if _, _, _, err := policy.classify(dir, d.Name); err != nil {
				missing = append(missing, qualified(dir, d.Name))
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("classification policy does not cover %d exported names: %s",
			len(missing), strings.Join(missing, ", "))
	}

	m := &Manifest{
		SchemaVersion: SchemaVersion,
		FrozenCommit:  FrozenCommit,
		Module:        Module,
		NoPercentage:  true,
	}

	// Root package.
	for _, d := range t.decls["."] {
		decl, err := classify(".", d.Name)
		if err != nil {
			return nil, err
		}
		decl.Kind = d.Kind
		decl.File = d.File
		m.Root.Decls = append(m.Root.Decls, decl)
	}
	m.Root.Denominator = len(m.Root.Decls)
	m.Root.Aliases = t.aliases["."]

	// Overlay packages.
	overlayDirs := make([]string, 0, len(t.decls))
	for dir := range t.decls {
		if dir != "." {
			overlayDirs = append(overlayDirs, dir)
		}
	}
	sort.Strings(overlayDirs)
	for _, dir := range overlayDirs {
		o := OverlaySection{Name: dir, Group: policy.PackageGroups[dir]}
		for _, d := range t.decls[dir] {
			decl, err := classify(dir, d.Name)
			if err != nil {
				return nil, err
			}
			decl.Kind = d.Kind
			decl.File = d.File
			o.Decls = append(o.Decls, decl)
		}
		o.Denominator = len(o.Decls)
		o.Aliases = t.aliases[dir]
		o.HasBridge, o.BridgeDylib = overlayBridge(t, dir)
		m.Overlays = append(m.Overlays, o)
	}

	// Build-tag variants.
	m.BuildTags.Files = t.tagged
	m.BuildTags.Denominator = len(t.tagged)

	// Examples and their capability references.
	for _, dir := range t.exDirs {
		refs := t.exRefs[dir]
		sort.Strings(refs)
		group, disp, milestone, err := policy.deriveExample(policy.ExampleGroups[dir], refs, rowOf)
		if err != nil {
			return nil, fmt.Errorf("example %s: %w", dir, err)
		}
		packages := t.exImports[dir]
		sort.Strings(packages)
		files := t.exFiles[dir]
		sort.Strings(files)
		m.Examples.Entries = append(m.Examples.Entries, Example{
			Dir:          dir,
			Files:        files,
			BuildTag:     t.exTags[dir],
			Packages:     packages,
			Capabilities: refs,
			Group:        group,
			Disposition:  string(disp),
			Milestone:    milestone,
		})
	}
	m.Examples.Denominator = len(m.Examples.Entries)

	// Feature groups: every group with at least one row. Counts are read
	// from the classified rows.
	groupCount := map[string]int{}
	for _, d := range m.Root.Decls {
		groupCount[d.Group]++
	}
	for _, o := range m.Overlays {
		for _, d := range o.Decls {
			groupCount[d.Group]++
		}
	}
	groupNames := make([]string, 0, len(groupCount))
	for g := range groupCount {
		groupNames = append(groupNames, g)
	}
	sort.Strings(groupNames)
	for _, g := range groupNames {
		spec := policy.Groups[g]
		m.FeatureGroups.Groups = append(m.FeatureGroups.Groups, FeatureGroup{
			Name:        g,
			Count:       groupCount[g],
			Disposition: string(spec.Disposition),
			Milestone:   spec.Milestone,
			Dependency:  spec.Dependency,
		})
	}
	m.FeatureGroups.Denominator = len(m.FeatureGroups.Groups)

	// Bridge inventory.
	m.Bridge.Dylibs = len(t.dylibs)
	m.Bridge.DylibPaths = t.dylibs
	m.Bridge.SwiftFiles = len(t.swift)
	for _, path := range t.swift {
		n, err := cdeclCount(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return nil, fmt.Errorf("count cdecl in %s: %w", path, err)
		}
		m.Bridge.CdeclDecls += n
	}
	m.Bridge.SwiftModules = len(t.packages)
	m.Bridge.Frameworks, err = frameworkBindings(root, t, policy.PackageGroups)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// overlayBridge reports whether a module vendors an embedded bridge dylib
// and the dylib path. The root module is "." (internal/embeddedbridge);
// every overlay is <name>/internal/embeddedbridge.
func overlayBridge(t *tree, dir string) (bool, string) {
	prefix := "internal/embeddedbridge/"
	if dir != "." {
		prefix = dir + "/internal/embeddedbridge/"
	}
	for _, d := range t.dylibs {
		if strings.HasPrefix(d, prefix) {
			return true, d
		}
	}
	return false, ""
}

// cdeclCount counts @_cdecl declarations in one Swift file. The file is read
// back from disk; a missing file is a failure, not a silent zero.
func cdeclCount(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strings.Count(string(data), "@_cdecl"), nil
}

// frameworkBindings records, per swift package module, the framework imports,
// the embedded dylib, and the cdecl count. The root module is internal/swift;
// every other module is one overlay.
func frameworkBindings(root string, t *tree, packageGroups map[string]string) ([]FrameworkBinding, error) {
	byModule := map[string]*FrameworkBinding{}
	for _, pkg := range t.packages {
		module := swiftModuleOf(pkg)
		if _, ok := byModule[module]; !ok {
			byModule[module] = &FrameworkBinding{Module: module}
		}
	}
	for _, path := range t.swift {
		if strings.HasSuffix(path, "Package.swift") {
			continue // manifest files are not sources; their imports are scaffolding
		}
		module := swiftModuleOf(filepath.ToSlash(filepath.Dir(path)))
		b, ok := byModule[module]
		if !ok {
			continue
		}
		n, err := cdeclCount(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return nil, fmt.Errorf("count cdecl in %s: %w", path, err)
		}
		b.Cdecls += n
		imps := swiftImports(filepath.Join(root, filepath.FromSlash(path)))
		for _, imp := range imps {
			if !contains(b.Imports, imp) {
				b.Imports = append(b.Imports, imp)
			}
		}
	}
	// The root module's dylib and each overlay's dylib, read from the tree.
	for module := range byModule {
		dir := "."
		if module != "root" {
			dir = module
		}
		if has, dylib := overlayBridge(t, dir); has {
			byModule[module].Dylib = dylib
		}
	}
	modules := make([]string, 0, len(byModule))
	for m := range byModule {
		modules = append(modules, m)
	}
	sort.Strings(modules)
	out := make([]FrameworkBinding, 0, len(modules))
	for _, m := range modules {
		b := byModule[m]
		sort.Strings(b.Imports)
		b.Kind = frameworkKind(b.Module, b.Imports)
		out = append(out, *b)
	}
	return out, nil
}

// swiftModuleOf maps a swift package directory (the package dir or one of
// its Sources subdirectories) to its sibling module label: internal/swift is
// the root module; <overlay>/internal/swift is the overlay.
func swiftModuleOf(pkgDir string) string {
	dir := filepath.ToSlash(pkgDir)
	dir = strings.TrimSuffix(dir, "/Sources")
	if dir == "internal/swift" {
		return "root"
	}
	return strings.TrimSuffix(dir, "/internal/swift")
}

// swiftImports returns the top-level import statements of a Swift source
// file, in file order.
func swiftImports(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "import ") {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(line, "import ")))
		}
	}
	return out
}

// frameworkKind classifies the framework a sibling module binds. The bound
// framework is the import other than the common Swift scaffolding
// (Foundation, SwiftUI, Observation, Spatial). The root module's kind is
// swift because its primary binding is SwiftUI; its AppKit and WebKit
// Objective-C adjuncts stay visible in the import list. The Swift frameworks
// the census meets are Charts, WorkoutKit, and Translation; every other bound
// framework (AVKit, AVFoundation, ARKit, SceneKit, SpriteKit, QuickLook,
// LocalAuthentication) is Objective-C.
func frameworkKind(module string, imports []string) string {
	if module == "root" {
		return "swift"
	}
	for _, imp := range imports {
		switch imp {
		case "Foundation", "SwiftUI", "Observation", "Spatial", "PackageDescription", "Darwin":
			continue
		}
		switch imp {
		case "Charts", "WorkoutKit", "Translation":
			return "swift"
		}
		return "objc"
	}
	return "swift"
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// MarshalJSON renders the manifest deterministically: fields in struct order,
// slices already sorted. The plain type avoids the Marshaler recursion.
func (m *Manifest) MarshalJSON() ([]byte, error) {
	type plain Manifest
	return json.MarshalIndent((*plain)(m), "", "  ")
}

package census

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// CheckTree is the M0 gate on a manifest read back from disk: it regenerates
// the manifest from the frozen tree at root and requires byte-for-byte
// equality with the checked-in manifest, then runs the semantic checks. Any
// difference — a removed declaration, a duplicated name, a hidden tagged
// file, a deleted example reference, or an edited policy — is an error.
func CheckTree(root string, want *Manifest, policy Policy) error {
	if want.SchemaVersion != SchemaVersion {
		return fmt.Errorf("manifest schema %d, expected %d", want.SchemaVersion, SchemaVersion)
	}
	if want.FrozenCommit != FrozenCommit {
		return fmt.Errorf("manifest frozen commit %s, expected %s", want.FrozenCommit, FrozenCommit)
	}
	if want.Module != Module {
		return fmt.Errorf("manifest module %s, expected %s", want.Module, Module)
	}
	if !want.NoPercentage {
		return fmt.Errorf("manifest publishes a percentage; the M0 gate forbids it until every row is implemented")
	}
	got, err := Generate(root, policy)
	if err != nil {
		return fmt.Errorf("regenerate census: %w", err)
	}
	gotJSON, err := got.MarshalJSON()
	if err != nil {
		return fmt.Errorf("marshal regenerated manifest: %w", err)
	}
	wantJSON, err := want.MarshalJSON()
	if err != nil {
		return fmt.Errorf("marshal checked-in manifest: %w", err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		return fmt.Errorf("regenerated manifest differs from the checked-in manifest (first difference: %s)",
			firstDiff(gotJSON, wantJSON))
	}
	if err := checkSemantics(want, policy); err != nil {
		return err
	}
	return nil
}

// checkSemantics verifies the checked-in manifest's invariants directly, so
// the gate is read from the file on disk, not from the in-memory result.
func checkSemantics(m *Manifest, policy Policy) error {
	valid := map[Disposition]bool{
		DispositionDirectNow: true, DispositionGeneric: true,
		DispositionGoAppKit: true, DispositionUnresolved: true,
	}
	roadmap := milestoneSet()
	groups := map[string]bool{}
	for _, g := range m.FeatureGroups.Groups {
		groups[g.Name] = true
	}
	checkRows := func(rows []Decl, label string) error {
		for _, d := range rows {
			if !valid[Disposition(d.Disposition)] {
				return fmt.Errorf("%s row %s has invalid disposition %q", label, d.Name, d.Disposition)
			}
			if d.Disposition == string(DispositionGeneric) {
				if !roadmap[d.Milestone] {
					return fmt.Errorf("%s row %s names unknown milestone %q", label, d.Name, d.Milestone)
				}
				inOrder := false
				for _, m := range policy.MilestoneOrder {
					if m == d.Milestone {
						inOrder = true
					}
				}
				if !inOrder {
					return fmt.Errorf("%s row %s names milestone %q outside the dependency order", label, d.Name, d.Milestone)
				}
			} else if d.Milestone != "" {
				return fmt.Errorf("%s row %s is %s but names milestone %q", label, d.Name, d.Disposition, d.Milestone)
			}
			if !groups[d.Group] {
				return fmt.Errorf("%s row %s names unknown feature group %q", label, d.Name, d.Group)
			}
		}
		return nil
	}

	if m.Root.Denominator != len(m.Root.Decls) || m.Root.Denominator == 0 {
		return fmt.Errorf("root denominator %d does not match %d rows and is not non-zero", m.Root.Denominator, len(m.Root.Decls))
	}
	if err := checkRows(m.Root.Decls, "root"); err != nil {
		return err
	}
	if m.BuildTags.Denominator != len(m.BuildTags.Files) || m.BuildTags.Denominator == 0 {
		return fmt.Errorf("build-tag denominator %d does not match %d tagged files", m.BuildTags.Denominator, len(m.BuildTags.Files))
	}
	for _, f := range m.BuildTags.Files {
		if f.Constraint == "" {
			return fmt.Errorf("tagged file %s has an empty constraint", f.Path)
		}
	}

	accounted := map[string]bool{}
	for _, d := range m.Root.Decls {
		accounted[qualified(".", d.Name)] = true
	}
	overlays := map[string]bool{}
	for _, o := range m.Overlays {
		if overlays[o.Name] {
			return fmt.Errorf("duplicate overlay %q", o.Name)
		}
		overlays[o.Name] = true
		if o.Denominator != len(o.Decls) || o.Denominator == 0 {
			return fmt.Errorf("overlay %s denominator %d does not match %d rows and is not non-zero", o.Name, o.Denominator, len(o.Decls))
		}
		if err := checkRows(o.Decls, "overlay."+o.Name); err != nil {
			return err
		}
		for _, d := range o.Decls {
			accounted[qualified(o.Name, d.Name)] = true
		}
	}
	if m.Examples.Denominator != len(m.Examples.Entries) || m.Examples.Denominator == 0 {
		return fmt.Errorf("example denominator %d does not match %d entries", m.Examples.Denominator, len(m.Examples.Entries))
	}
	for _, e := range m.Examples.Entries {
		if len(e.Capabilities) == 0 {
			return fmt.Errorf("example %s references no accounted capability", e.Dir)
		}
		for _, c := range e.Capabilities {
			if !accounted[c] {
				return fmt.Errorf("example %s references unaccounted capability %s", e.Dir, c)
			}
		}
		if !groups[e.Group] {
			return fmt.Errorf("example %s names unknown feature group %q", e.Dir, e.Group)
		}
	}
	if m.FeatureGroups.Denominator != len(m.FeatureGroups.Groups) {
		return fmt.Errorf("feature-group denominator %d does not match %d groups", m.FeatureGroups.Denominator, len(m.FeatureGroups.Groups))
	}
	groupCount := map[string]int{}
	for _, d := range m.Root.Decls {
		groupCount[d.Group]++
	}
	for _, o := range m.Overlays {
		for _, d := range o.Decls {
			groupCount[d.Group]++
		}
	}
	for _, g := range m.FeatureGroups.Groups {
		if !valid[Disposition(g.Disposition)] {
			return fmt.Errorf("group %s has invalid disposition %q", g.Name, g.Disposition)
		}
		if g.Disposition == string(DispositionGeneric) && !roadmap[g.Milestone] {
			return fmt.Errorf("group %s names unknown milestone %q", g.Name, g.Milestone)
		}
		if got := groupCount[g.Name]; got != g.Count {
			return fmt.Errorf("group %s count %d does not match %d classified rows", g.Name, g.Count, got)
		}
	}
	return nil
}

// firstDiff finds the first differing byte offset between two JSON documents
// and reports the surrounding text, so a failed gate names the first row that
// drifted.
func firstDiff(a, b []byte) string {
	if bytes.Equal(a, b) {
		return ""
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	lo, hi := i-80, i+80
	if lo < 0 {
		lo = 0
	}
	if hi > n {
		hi = n
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "offset %d: regenerated %q", i, string(a[lo:hi]))
	if i < len(b) {
		fmt.Fprintf(&sb, " vs checked-in %q", string(b[lo:hi]))
	} else {
		sb.WriteString(" (checked-in is shorter)")
	}
	return sb.String()
}

// ManifestFromJSON decodes a manifest from its JSON bytes.
func ManifestFromJSON(data []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

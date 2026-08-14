package census

import (
	"fmt"
	"sort"
	"strings"
)

// Policy is the checked-in M0 classification policy. It maps every exported
// sibling name to exactly one feature group and disposition; a generic row
// names the roadmap milestone that supplies the capability. The policy is
// data, checked in beside the manifest: editing it without regenerating the
// manifest makes validation RED.
type Policy struct {
	// Groups is the feature taxonomy: group name -> disposition and
	// supplying milestone.
	Groups map[string]GroupSpec
	// Exact overrides by qualified name (root.Name or overlay.<dir>.Name).
	Exact map[string]RowSpec
	// Families are ordered prefix rules for the root package. The first
	// rule whose prefix matches an unhandled name wins.
	Families []FamilyRule
	// PackageGroups gives every non-root package its default group.
	PackageGroups map[string]string
	// ExampleGroups is the curated primary behavior area of every example
	// directory, aligned with roadmap section 5.3. The example's
	// disposition and milestone are still derived mechanically from its
	// references; the group names the behavior area the example primarily
	// exercises.
	ExampleGroups map[string]string
	// MilestoneOrder is a linear extension of the roadmap dependency order
	// (section 7) used to derive example dispositions from their
	// references. It must contain every supplying milestone.
	MilestoneOrder []string
}

// GroupSpec is the classification of one feature group.
type GroupSpec struct {
	Disposition Disposition
	Milestone   string // required when Disposition == DispositionGeneric
	Dependency  string
}

// RowSpec overrides a group's classification for one exported name. Group may
// be empty to keep the package default; Disposition empty keeps the group's.
type RowSpec struct {
	Group       string
	Disposition Disposition
	Milestone   string
}

// FamilyRule classifies a name by prefix.
type FamilyRule struct {
	Prefixes []string
	Group    string
}

// classify assigns group, disposition, and milestone to one exported name in
// one package dir. It fails when the name is not covered, so a policy that
// silently omits a row is a generation error, not a guessed default.
func (p *Policy) classify(dir, name string) (string, Disposition, string, error) {
	q := qualified(dir, name)
	if spec, ok := p.Exact[q]; ok {
		return p.apply(spec.Group, spec.Disposition, spec.Milestone, dir, name, q, true)
	}
	if dir != "." {
		group, ok := p.PackageGroups[dir]
		if !ok {
			return "", "", "", fmt.Errorf("package %s has no default group and %s is not classified", dir, q)
		}
		return p.apply(group, "", "", dir, name, q, true)
	}
	for _, rule := range p.Families {
		for _, prefix := range rule.Prefixes {
			if strings.HasPrefix(name, prefix) {
				return p.apply(rule.Group, "", "", dir, name, q, true)
			}
		}
	}
	return "", "", "", fmt.Errorf("exported name %s is not classified", q)
}

func (p *Policy) apply(group string, disp Disposition, milestone, dir, name, q string, checkGroup bool) (string, Disposition, string, error) {
	if group == "" {
		if dir == "." {
			return "", "", "", fmt.Errorf("row %s needs a group", q)
		}
		group = p.PackageGroups[dir]
	}
	spec, ok := p.Groups[group]
	if !ok {
		return "", "", "", fmt.Errorf("row %s names unknown group %s", q, group)
	}
	d := disp
	if d == "" {
		d = spec.Disposition
	}
	m := milestone
	if m == "" && d == DispositionGeneric {
		m = spec.Milestone
	}
	if d == DispositionGeneric && m == "" {
		return "", "", "", fmt.Errorf("row %s is generic without a supplying milestone", q)
	}
	if d != DispositionGeneric && m != "" {
		return "", "", "", fmt.Errorf("row %s is %s but names milestone %s", q, d, m)
	}
	return group, d, m, nil
}

// deriveExample derives an example's disposition and milestone from its
// referenced capabilities: the referenced capability with the highest
// disposition rank and, for generic rows, the latest supplying milestone in
// MilestoneOrder decides. Ties keep the first capability in sorted order, so
// the derivation is deterministic. The group is the curated primary behavior
// area from the policy.
func (p *Policy) deriveExample(group string, refs []string, rowOf map[string]declRow) (string, Disposition, string, error) {
	if len(refs) == 0 {
		return "", "", "", fmt.Errorf("example references no accounted capability")
	}
	if group == "" {
		return "", "", "", fmt.Errorf("example has no curated group")
	}
	if _, ok := p.Groups[group]; !ok {
		return "", "", "", fmt.Errorf("example names unknown group %s", group)
	}
	rank := map[Disposition]int{
		DispositionDirectNow:  1,
		DispositionGoAppKit:   2,
		DispositionGeneric:    3,
		DispositionUnresolved: 4,
	}
	milestoneRank := map[string]int{}
	for i, m := range p.MilestoneOrder {
		milestoneRank[m] = i
	}
	var best string
	var bestDisp Disposition
	var bestMile string
	bestRank := 0
	bestMileRank := -1
	sorted := append([]string(nil), refs...)
	sort.Strings(sorted)
	for _, q := range sorted {
		r, ok := rowOf[q]
		if !ok {
			return "", "", "", fmt.Errorf("example references unaccounted capability %s", q)
		}
		rr := rank[r.disposition]
		mr := -1
		if r.disposition == DispositionGeneric {
			mr = milestoneRank[r.milestone]
			if mr < 0 {
				return "", "", "", fmt.Errorf("capability %s names unknown supplying milestone %s", q, r.milestone)
			}
		}
		if rr > bestRank || (rr == bestRank && r.disposition == DispositionGeneric && mr > bestMileRank) {
			best, bestDisp, bestMile = q, r.disposition, r.milestone
			bestRank, bestMileRank = rr, mr
		}
	}
	if best == "" {
		return "", "", "", fmt.Errorf("example references no accounted capability")
	}
	return group, bestDisp, bestMile, nil
}

// declRow is the classification of one capability, used by example
// derivation.
type declRow struct {
	group       string
	disposition Disposition
	milestone   string
}

// milestoneSet returns true when the milestone id exists in the roadmap
// milestone table (section 6).
func milestoneSet() map[string]bool {
	return map[string]bool{
		"B0": true, "B1": true, "B2": true, "B3": true, "B4": true,
		"D1": true, "D2": true,
		"T1": true, "T2": true, "T3": true,
		"C1": true, "C2": true, "A1": true, "A2": true,
		"G1": true, "G2": true,
		"M0": true,
		"S1": true, "S2": true, "S3": true, "S4": true, "S5": true, "S6": true,
		"F0": true, "F1": true, "F2": true,
		"R1": true,
	}
}

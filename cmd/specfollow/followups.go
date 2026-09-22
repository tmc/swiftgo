// Package main implements specfollow, which generates the forward-navigation
// block in a spec that a later record declares it follows up on.
//
// The motivating failure, 2026-09-22: a session re-derived a solved problem
// because docs/specs/formatstyle-three-gates-2026-09-21.md poses an open
// question that docs/specs/formatstyle-mangler-typekinds-2026-09-21.md
// answered the day before, and the older record carries no pointer to the
// newer one. A reader who starts at the parent cannot reach the answer.
//
// Citation direction is the whole problem. Citations point backward, from the
// newer record to the older one, so the older record -- which is where a
// reader starts -- accumulates no navigation at all. Four specs cite
// formatstyle-three-gates and none of them made the answer reachable from it.
// This tool inverts the declared edges and writes the forward half.
//
// Why a declaration and not inference: a linter cannot discover from prose
// which later record answers an earlier question. The newer record declares
// the edge, naming the specific question it answers, and this tool only
// inverts what was declared. Nothing here detects undeclared supersession,
// and it does not try to.
//
// The relationship is follows-up-on, never supersedes. Answering one open
// question does not retire a record, and marking a whole parent superseded on
// that evidence would be a stronger claim than the evidence supports. If a
// particular claim is later shown false, the existing device for that is a
// dated WITHDRAWN or CORRECTED banner on the claim itself.
//
// Generated blocks are not census evidence. A generated backlink must never
// satisfy a gate that asks whether somebody has decided about a record: the
// generator would then be answering the question it exists to be measured by.
// That is the observer problem cmd/speclint/payload_census_test.go names.
// GeneratedSpan reports the extent of the generated region so a census can
// subtract it.
//
// This is navigation, not adjudication. Whether the newer record's answer is
// correct, or still current, is a question for a reader; nothing here reads
// either record's prose.
//
// Usage:
//
//	go run ./cmd/specfollow [-root dir] [-n]
package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	declBegin = "<!-- relationship:begin -->"
	declEnd   = "<!-- relationship:end -->"
	genBegin  = "<!-- generated:followups:begin -->"
	genEnd    = "<!-- generated:followups:end -->"
)

// An Edge is one declared follows-up-on. Child is the newer record, which
// declared the edge; Parent is the older record it answers a question from and
// the one that gains the generated forward link.
type Edge struct {
	Parent   string
	Child    string
	Question string
}

// ParseDeclarations returns the edges declared in the text of spec child.
// A declaration is a relationship block holding exactly the keys
// follows-up-on and question; anything else is an error, so a misspelled key
// is reported rather than dropped.
func ParseDeclarations(text, child string) ([]Edge, error) {
	var edges []Edge
	rest := text
	for {
		i := strings.Index(rest, declBegin)
		if i < 0 {
			return edges, nil
		}
		rest = rest[i+len(declBegin):]
		j := strings.Index(rest, declEnd)
		if j < 0 {
			return nil, fmt.Errorf("relationship block is not closed")
		}
		body := rest[:j]
		rest = rest[j+len(declEnd):]

		e := Edge{Child: child}
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				return nil, fmt.Errorf("relationship block: %q is not key: value", line)
			}
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			switch key {
			case "follows-up-on":
				if e.Parent != "" {
					return nil, fmt.Errorf("relationship block: follows-up-on given twice")
				}
				e.Parent = value
			case "question":
				if e.Question != "" {
					return nil, fmt.Errorf("relationship block: question given twice")
				}
				e.Question = value
			case "supersedes":
				return nil, fmt.Errorf("relationship block: supersedes is not an accepted relationship; " +
					"withdraw the individual claim with a dated banner instead")
			default:
				return nil, fmt.Errorf("relationship block: unknown key %q", key)
			}
		}
		if e.Parent == "" {
			return nil, fmt.Errorf("relationship block: no follows-up-on target")
		}
		if e.Question == "" {
			return nil, fmt.Errorf("relationship block: %s names no question; "+
				"a relationship that does not say what it answers is not navigation", e.Parent)
		}
		if e.Parent == child {
			return nil, fmt.Errorf("relationship block: %s follows up on itself", child)
		}
		edges = append(edges, e)
	}
}

// Render returns the generated forward-navigation block for edges, which must
// all name the same parent.
func Render(edges []Edge) string {
	sort.Slice(edges, func(i, j int) bool { return edges[i].Child < edges[j].Child })
	var b strings.Builder
	b.WriteString(genBegin + "\n")
	b.WriteString("\n## Followed up on by\n\n")
	b.WriteString("Generated by cmd/specfollow from declarations in the records below.\n")
	b.WriteString("Do not edit. Not census evidence: a generated link records that somebody\n")
	b.WriteString("declared an edge, never that anybody decided about this record.\n\n")
	for _, e := range edges {
		fmt.Fprintf(&b, "- %s\n", e.Child)
		fmt.Fprintf(&b, "  answers: %s\n", e.Question)
	}
	b.WriteString("\n" + genEnd + "\n")
	return b.String()
}

// GeneratedSpan reports the half-open byte range of the generated region in
// text, or ok false when there is none. A census subtracts this range before
// counting a record's evidence.
func GeneratedSpan(text string) (start, end int, ok bool) {
	i := strings.Index(text, genBegin)
	if i < 0 {
		return 0, 0, false
	}
	j := strings.Index(text[i:], genEnd)
	if j < 0 {
		return 0, 0, false
	}
	return i, i + j + len(genEnd), true
}

// Replace returns text with its generated region set to block, appending the
// region when text has none. Appending is what keeps the rewrite
// line-preserving: docs/specs citations pin line numbers, and inserting the
// block anywhere else would move every line below it.
func Replace(text, block string) (string, error) {
	start, end, ok := GeneratedSpan(text)
	if !ok {
		if strings.Contains(text, genBegin) || strings.Contains(text, genEnd) {
			return "", fmt.Errorf("generated region is not closed")
		}
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return text + "\n" + block, nil
	}
	return text[:start] + strings.TrimSuffix(block, "\n") + text[end:], nil
}

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed proven.json
var provenJSON []byte

// A provenLedger is the hand-adjudicated record of what has actually been
// executed against Swift. It is the only verification number this repository
// has: every other count here says a declaration was emitted, which is a
// statement about the generator and not about Swift.
//
// It is a ledger of counts and prose, not of identities, so nothing can join
// it to the census. That is a real limit and the report says so rather than
// implying the two were reconciled.
type provenLedger struct {
	Comment string `json:"comment"`
	Updated string `json:"updated"`
	// Reachable is the denominator in force when the ledger was written.
	// It is not today's: the census reclassifies, so a proven rate and an
	// accepted rate computed years apart are not on one scale.
	Reachable   int            `json:"reachable"`
	Buckets     []provenBucket `json:"buckets"`
	TotalProven int            `json:"total_proven"`
	TotalScoped int            `json:"total_scoped"`
}

// A provenBucket is one adjudicated cohort. Scoped is how many identities the
// review looked at, Proven how many of them carried a non-echo witness.
type provenBucket struct {
	Name   string `json:"name"`
	Proven int    `json:"proven"`
	Scoped int    `json:"scoped"`
	Note   string `json:"note"`
}

func loadProvenLedger() (provenLedger, error) {
	var l provenLedger
	if err := json.Unmarshal(provenJSON, &l); err != nil {
		return l, fmt.Errorf("parsing proven ledger: %w", err)
	}
	return l, nil
}

// progressReport renders the accepted count beside the proven one. They are
// printed together because neither is honest alone: accepted read by itself
// claims verification the generator never did, and proven read by itself
// hides how much has been built since it was adjudicated.
//
// now is a parameter so the staleness line is testable.
func progressReport(summary Summary, l provenLedger, now time.Time) string {
	var b strings.Builder
	b.WriteString("swiftgo progress\n\n")
	accepted := fmt.Sprintf("  accepted  %5d of %d reachable  %.2f%%",
		summary.Accepted, summary.ReachableDenominator, summary.ReachablePct)
	proven := fmt.Sprintf("  proven    %5d", l.TotalProven)
	pad := len(accepted)
	if len(proven) > pad {
		pad = len(proven)
	}
	fmt.Fprintf(&b, "%-*s   a binding exists\n", pad, accepted)
	fmt.Fprintf(&b, "%-*s   an executed differential ran\n", pad, proven)

	age := "of unknown age"
	if t, err := time.Parse("2006-01-02", l.Updated); err == nil {
		age = fmt.Sprintf("%d days old", int(now.Sub(t).Hours()/24))
	}
	fmt.Fprintf(&b, `
  %d of %d is a ceiling, not a rate. The proven count was adjudicated on
  %s and is %s; every declaration accepted since is unproven by
  construction, so the true fraction can only have fallen. The ledger's own
  denominator was %d reachable and today's is %d, so its %.3f%% and the
  %.2f%% above are not on one scale and must not be subtracted.
`, l.TotalProven, summary.Accepted, l.Updated, age,
		l.Reachable, summary.ReachableDenominator,
		percent(l.TotalProven, l.Reachable), summary.ReachablePct)

	buckets := append([]provenBucket(nil), l.Buckets...)
	sort.Slice(buckets, func(i, j int) bool {
		a, c := buckets[i].Scoped-buckets[i].Proven, buckets[j].Scoped-buckets[j].Proven
		if a != c {
			return a > c
		}
		return buckets[i].Name < buckets[j].Name
	})
	b.WriteString("\n  largest unproven cohorts (scoped review size, not a prediction)\n")
	b.WriteString("    proven  scoped  unproven  cohort\n")
	for i, k := range buckets {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&b, "    %6d  %6d  %8d  %s\n", k.Proven, k.Scoped, k.Scoped-k.Proven, k.Name)
	}
	fmt.Fprintf(&b, "  %d cohorts, %d unproven of %d reviewed identities.\n",
		len(l.Buckets), l.TotalScoped-l.TotalProven, l.TotalScoped)
	b.WriteString("  ledger: cmd/sdkcensus/proven.json; it records counts, not\n")
	b.WriteString("  identities, so nothing joins it to the census above.\n")
	return b.String()
}

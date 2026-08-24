//go:build darwin && arm64

package swiftui

import (
	"fmt"
	"strings"
	"testing"
)

// TestForEachDuplicateIDRefused closes the keyed-duplicate gap
// (docs/specs/s2-decomposition-2026-08-23.md): two DISTINCT children carrying
// the same caller-supplied id must be refused Go-side, by key equality — a
// mechanism distinct from the pointer-identity refusal, which this test also
// proves still fires for the same child passed twice under different ids.
func TestForEachDuplicateIDRefused(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			// Distinct children (different text values), equal ids.
			var firstUse bool
			v1, err := a.Text("first")
			if err != nil {
				return err
			}
			v2, err := a.Text("second")
			if err != nil {
				return err
			}
			_, err = a.ForEachIDs([]int64{7, 7}, func(id int64) *View {
				if !firstUse {
					firstUse = true
					return v1
				}
				return v2
			})
			if err == nil || !strings.Contains(err.Error(), "duplicate ForEach id 7") {
				return fmt.Errorf("duplicate id: %v", err)
			}

			// The same child value twice under DISTINCT ids keeps firing the
			// pointer-identity refusal, not the new one.
			_, err = a.ForEachIDs([]int64{7, 3}, func(int64) *View { return v1 })
			if err == nil || !strings.Contains(err.Error(), "duplicate ForEach child") {
				return fmt.Errorf("duplicate child: %v", err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Control: valid non-contiguous caller-supplied ids are accepted and each
// child observes its own id.
func TestForEachCallerIDsConstruct(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			seen := map[int64]bool{}
			v, err := a.ForEachIDs([]int64{42, 9}, func(id int64) *View {
				if seen[id] {
					return nil
				}
				seen[id] = true
				tv, terr := a.Text(fmt.Sprintf("id-%d", id))
				if terr != nil {
					return nil
				}
				return tv
			})
			if err != nil {
				return err
			}
			if len(seen) != 2 || !seen[42] || !seen[9] {
				return fmt.Errorf("content saw wrong ids: %v", seen)
			}
			return v.Close()
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

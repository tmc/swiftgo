package swiftgen

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
)

// SwiftUICandidate is one SwiftUI operation selected from the bridge census.
//
// A candidate is not a generated call. Most SwiftUI operations have generic,
// opaque-result, or value-layout requirements that Generator does not yet
// lower. The candidate list is the declaration source for that future work;
// ResolveSwiftUICandidates keeps a mangled spelling from being mistaken for an
// entry point.
type SwiftUICandidate struct {
	Wrapper string
	API     string
	Symbol  string
}

// LoadSwiftUICandidates reads the census emitted by the E4 survey. It retains
// only rows whose symbol was selected and exported in SwiftUICore.
func LoadSwiftUICandidates(path string) ([]SwiftUICandidate, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open SwiftUI census: %w", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	head, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read SwiftUI census header: %w", err)
	}
	if len(head) != 5 || head[0] != "cdecl_name" || head[3] != "exported_in_tbd" {
		return nil, fmt.Errorf("read SwiftUI census: unexpected header %q", head)
	}
	var out []SwiftUICandidate
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read SwiftUI census: %w", err)
		}
		if len(record) != len(head) {
			return nil, fmt.Errorf("read SwiftUI census: got %d fields, want %d", len(record), len(head))
		}
		if record[3] != "yes" || record[2] == "" {
			continue
		}
		out = append(out, SwiftUICandidate{Wrapper: record[0], API: record[1], Symbol: record[2]})
	}
	return out, nil
}

// ResolveSwiftUICandidates checks each selected operation against the image.
// It returns the first unresolved candidate so callers cannot silently treat a
// stale census as a declaration source.
func ResolveSwiftUICandidates(candidates []SwiftUICandidate, probe func(string) error) error {
	if probe == nil {
		return fmt.Errorf("resolve SwiftUI candidates: nil symbol probe")
	}
	for _, candidate := range candidates {
		if candidate.Symbol == "" {
			return fmt.Errorf("resolve SwiftUI candidate %q: empty symbol", candidate.Wrapper)
		}
		if err := probe(candidate.Symbol); err != nil {
			return fmt.Errorf("resolve SwiftUI candidate %q (%s): %w", candidate.Wrapper, candidate.Symbol, err)
		}
	}
	return nil
}

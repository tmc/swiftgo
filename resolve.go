package swiftgo

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tmc/swiftgo/internal/machoexport"
)

type indexedExport struct {
	mangled   string
	demangled string
	addr      uintptr
}

type symbolIndex struct {
	byDemangled map[string][]indexedExport
	byQual      map[string][]indexedExport
	byUnqual    map[string][]indexedExport
}

var errUnmangledNotFound = errors.New("unmangled symbol not found")

// nonCallableDemangledPrefixes filters out Swift metadata, descriptors, thunks,
// and auxiliary symbols when matching base function names like "MyModule.add(_:_:)".
var nonCallableDemangledPrefixes = []string{
	"async function pointer to ",
	"closure #",
	"direct field offset ",
	"dispatch thunk of ",
	"key path ",
	"method descriptor ",
	"nominal type descriptor ",
	"outlined ",
	"partial apply ",
	"property descriptor ",
	"protocol ",
	"reabstraction thunk ",
	"reflection metadata ",
	"type metadata ",
	"value witness ",
	"vtable ",
}

func looksUnmangledSwiftName(name string) bool {
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, "$s") || strings.HasPrefix(name, "$S") ||
		strings.HasPrefix(name, "_$s") || strings.HasPrefix(name, "_$S") ||
		strings.HasPrefix(name, "_T") {
		return false
	}
	return strings.ContainsAny(name, ".(")
}

func (l *Library) ensureExportIndex(gen uint64) (*symbolIndex, error) {
	l.exportMu.Lock()
	defer l.exportMu.Unlock()

	if l.gen.Load() != gen {
		return nil, ErrClosed
	}
	if l.exportIndex != nil {
		return l.exportIndex, nil
	}

	idx, err := l.buildIndexForPrefix(gen, "_$s")
	if err != nil {
		return nil, err
	}

	if l.gen.Load() != gen {
		return nil, ErrClosed
	}
	l.exportIndex = idx
	return idx, nil
}

func (l *Library) resolveUnmangled(gen uint64, name string) (uintptr, error) {
	// Fast prefix-scoped trie lookup for module-qualified names when the full
	// export index has not been built yet, avoiding demangling an entire system
	// framework for a single symbol lookup.
	l.exportMu.Lock()
	alreadyIndexed := l.exportIndex != nil
	l.exportMu.Unlock()

	if !alreadyIndexed {
		if prefix, ok := machoexport.SwiftSymbolPrefix(name); ok {
			addr, err := l.resolveUnmangledPrefix(gen, name, prefix)
			if err == nil || errors.Is(err, ErrClosed) || errors.Is(err, ErrAmbiguousSymbol) {
				return addr, err
			}
			// Fall back to full "_$s" scan if not found under prefix (e.g.
			// cross-module extensions or @_originallyDefinedIn re-exports).
		}
	}

	idx, err := l.ensureExportIndex(gen)
	if err != nil {
		return 0, err
	}
	return lookupInIndex(idx, name)
}

func (l *Library) resolveUnmangledPrefix(gen uint64, name, prefix string) (uintptr, error) {
	if l.gen.Load() != gen {
		return 0, ErrClosed
	}
	idx, err := l.buildIndexForPrefix(gen, prefix)
	if err != nil {
		return 0, err
	}
	if len(idx.byDemangled) == 0 {
		return 0, errUnmangledNotFound
	}
	if l.gen.Load() != gen {
		return 0, ErrClosed
	}
	return lookupInIndex(idx, name)
}

func (l *Library) buildIndexForPrefix(gen uint64, prefix string) (*symbolIndex, error) {
	idx := &symbolIndex{
		byDemangled: make(map[string][]indexedExport),
		byQual:      make(map[string][]indexedExport),
		byUnqual:    make(map[string][]indexedExport),
	}
	seen := make(map[uintptr]struct{})
	var firstErr error
	var okCount int

	for _, li := range l.snapshotImages() {
		if l.gen.Load() != gen {
			return nil, ErrClosed
		}
		mimg, err := machoexport.FindImage(li.path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		exports, err := mimg.ReadExportsWithReexports(prefix)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		okCount++
		l.addExportsToIndex(idx, li, exports, seen)
	}
	if okCount == 0 && firstErr != nil {
		return nil, firstErr
	}

	for _, m := range []map[string][]indexedExport{idx.byDemangled, idx.byQual, idx.byUnqual} {
		for k, list := range m {
			if len(list) > 1 {
				slices.SortFunc(list, func(a, b indexedExport) int {
					return cmp.Compare(a.demangled, b.demangled)
				})
				m[k] = list
			}
		}
	}
	return idx, nil
}

func (l *Library) addExportsToIndex(idx *symbolIndex, li loadedImage, exports []machoexport.Export, seen map[uintptr]struct{}) {
	for _, exp := range exports {
		demangled, err := l.rt.Demangle(exp.Name)
		if err != nil || demangled == "" {
			continue
		}
		addr := exp.Address
		if addr == 0 && (exp.Reexport || exp.StubAndResolver) {
			if resolved, rerr := li.img.Symbol(exp.Name); rerr == nil {
				addr = resolved
			}
		}
		if addr == 0 {
			continue
		}
		if _, dup := seen[addr]; dup {
			continue
		}
		seen[addr] = struct{}{}
		entry := indexedExport{
			mangled:   exp.Name,
			demangled: demangled,
			addr:      addr,
		}
		idx.byDemangled[demangled] = append(idx.byDemangled[demangled], entry)

		if qual, unqual, ok := canonicalCallableName(demangled); ok {
			idx.byQual[qual] = append(idx.byQual[qual], entry)
			if unqual != "" {
				idx.byUnqual[unqual] = append(idx.byUnqual[unqual], entry)
			}
		}
	}
}

func lookupInIndex(idx *symbolIndex, name string) (uintptr, error) {
	for _, table := range []map[string][]indexedExport{idx.byDemangled, idx.byQual, idx.byUnqual} {
		matches := table[name]
		if len(matches) == 0 {
			continue
		}
		if len(matches) == 1 {
			return matches[0].addr, nil
		}
		cands := make([]string, len(matches))
		for i, m := range matches {
			cands[i] = m.demangled
		}
		return 0, fmt.Errorf("%w: %q matches %s", ErrAmbiguousSymbol, name, strings.Join(cands, "; "))
	}
	return 0, errUnmangledNotFound
}

// canonicalCallableName extracts the Swift labeled function name
// ("MyModule.add(_:_:)" and "add(_:_:)") from a demangled Swift function
// signature ("MyModule.add(Swift.Int, Swift.Int) -> Swift.Int").
func canonicalCallableName(demangled string) (qual, unqual string, ok bool) {
	for _, pfx := range nonCallableDemangledPrefixes {
		if strings.HasPrefix(demangled, pfx) {
			return "", "", false
		}
	}
	// Find the top-level parameter list '(' skipping generic '<...>' clauses.
	openParen := -1
	genericStart := -1
	angleDepth := 0
	for i := 0; i < len(demangled); i++ {
		switch demangled[i] {
		case '<':
			if angleDepth == 0 && genericStart < 0 {
				genericStart = i
			}
			angleDepth++
		case '>':
			if angleDepth > 0 {
				angleDepth--
			}
		case '(':
			if angleDepth == 0 {
				openParen = i
			}
		}
		if openParen >= 0 {
			break
		}
	}
	if openParen <= 0 {
		return "", "", false
	}

	head := demangled[:openParen]
	if genericStart >= 0 {
		head = demangled[:genericStart]
	}
	if strings.ContainsAny(head, " \t") {
		return "", "", false
	}
	dot := strings.IndexByte(head, '.')
	if dot <= 0 || dot == len(head)-1 {
		return "", "", false
	}

	closeParen := matchingParen(demangled, openParen)
	if closeParen < 0 {
		return "", "", false
	}
	labels, ok := parseArgLabels(demangled[openParen+1 : closeParen])
	if !ok {
		return "", "", false
	}

	var b strings.Builder
	b.WriteString(head)
	b.WriteByte('(')
	for _, lbl := range labels {
		b.WriteString(lbl)
		b.WriteByte(':')
	}
	b.WriteByte(')')
	qual = b.String()
	unqual = qual[dot+1:]
	return qual, unqual, true
}

func matchingParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseArgLabels(paramsRaw string) ([]string, bool) {
	paramsRaw = strings.TrimSpace(paramsRaw)
	if paramsRaw == "" {
		return nil, true
	}
	var parts []string
	depthParen, depthAngle, depthBracket := 0, 0, 0
	start := 0
	for i := 0; i < len(paramsRaw); i++ {
		switch paramsRaw[i] {
		case '(':
			depthParen++
		case ')':
			depthParen--
		case '<':
			depthAngle++
		case '>':
			if i == 0 || paramsRaw[i-1] != '-' {
				depthAngle--
			}
		case '[':
			depthBracket++
		case ']':
			depthBracket--
		case ',':
			if depthParen == 0 && depthAngle == 0 && depthBracket == 0 {
				parts = append(parts, strings.TrimSpace(paramsRaw[start:i]))
				start = i + 1
			}
		}
	}
	if depthParen != 0 || depthAngle != 0 || depthBracket != 0 {
		return nil, false
	}
	parts = append(parts, strings.TrimSpace(paramsRaw[start:]))

	labels := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
		colon := topLevelColon(p)
		if colon < 0 {
			labels = append(labels, "_")
			continue
		}
		lbl := strings.TrimSpace(p[:colon])
		if lbl == "" || strings.ContainsAny(lbl, " \t()<>[]") {
			labels = append(labels, "_")
			continue
		}
		labels = append(labels, lbl)
	}
	return labels, true
}

func topLevelColon(s string) int {
	depthParen, depthAngle, depthBracket := 0, 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depthParen++
		case ')':
			depthParen--
		case '<':
			depthAngle++
		case '>':
			if i == 0 || s[i-1] != '-' {
				depthAngle--
			}
		case '[':
			depthBracket++
		case ']':
			depthBracket--
		case ':':
			if depthParen == 0 && depthAngle == 0 && depthBracket == 0 {
				return i
			}
		}
	}
	return -1
}

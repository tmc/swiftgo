// Package treecopy copies a source tree into a scratch directory, pruning the
// directories that a live checkout writes to underneath a reader.
//
// The mutation teeth in swiftarray and swiftmangle copy the whole module root
// so that a mutation never touches the checkout under test. They used to do it
// with cp -R, which has no exclusion vocabulary and no tolerance for an entry
// that disappears between readdir and open: cp exits 1 and the tooth fails for
// a reason that has nothing to do with the mutation it was measuring. The
// module root is written during a test run by the generator's scratch packages,
// by git, and by concurrent agent worktrees, none of which a test binary can
// serialize against.
//
// So Copy prunes the volatile regions by name and treats a vanished entry as a
// skip rather than an error. The prune list is the one the repository's other
// module-root readers already use, so the copiers agree with them instead of
// being the two exceptions.
package treecopy

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// PruneDirs are the directory base names Copy does not descend into.
//
// It matches the skip lists in swiftgen's drift and manifest gates and in
// internal/census: .git and the excluded scratch areas hold no source the
// copies need, testdata holds the generator's own scratch packages, and
// .claude/worktrees holds a half-finished copy of every generated package per
// concurrent workflow.
var PruneDirs = []string{".git", ".claude", "scratch", "testdata", "node_modules"}

// TestdataScratchPrefixes are the os.MkdirTemp patterns this repository's tests
// pass to create a throwaway package inside a testdata directory.
//
// TestScratchCoversEveryInTreeTempPattern reads the module's test sources and
// requires this list to cover every one of them.
var TestdataScratchPrefixes = []string{
	"dataresultgen",
	"gen",
	"swiftcallcopy",
	"swiftclosurecopy",
	"swiftinterfacecopy",
	"v1urlgen",
}

// RootScratchPrefixes are the same, for the directories created at the module
// root rather than inside a testdata directory.
var RootScratchPrefixes = []string{"swiftgencopy"}

// Scratch reports whether the directory at the slash-separated source-relative
// path rel is one a live test run creates and deletes inside the checkout.
//
// It is separate from PruneDirs because a copy that must build swiftgen cannot
// prune testdata wholesale -- that package's //go:embed directives name files
// under it -- and yet must still skip the throwaway packages its own tests
// write there. Scratch is that narrower rule, and it matches by parent so that
// it means the same thing whether the copy starts at the module root or inside
// a single package.
func Scratch(rel string) bool {
	rel = path.Clean(rel)
	dir, name := path.Split(rel)
	if path.Base(path.Clean(dir)) == "testdata" {
		return hasAnyPrefix(name, TestdataScratchPrefixes)
	}
	if dir == "" {
		return hasAnyPrefix(name, RootScratchPrefixes)
	}
	return false
}

// KeepTestdata is a Copier.Prune rule for a copy of the module that must keep
// testdata: it prunes the repository-metadata and excluded regions and the
// scratch directories, and nothing else.
func KeepTestdata(rel string) bool {
	switch path.Base(rel) {
	case ".git", ".claude", "scratch", "node_modules":
		return true
	}
	return Scratch(rel)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// Result reports what a copy did not carry across. Callers log it: a prune list
// that silently grew is how a copy becomes vacuous and its gate becomes green
// for the wrong reason.
type Result struct {
	// Pruned holds the source-relative paths skipped by name.
	Pruned []string

	// Vanished holds the source-relative paths that existed when their
	// parent was read and were gone when Copy reached them.
	Vanished []string
}

// A Copier copies a tree with a caller-chosen prune rule.
//
// The zero Copier is the module-root rule and is what Copy uses. A copier that
// must keep part of a pruned region sets Prune: swiftgen copies its own package
// directory, whose //go:embed directives name files under testdata, so it
// cannot prune testdata wholesale the way a module-root copy does. It prunes
// only the scratch packages its tests create underneath it.
type Copier struct {
	// Prune reports whether to skip the directory at the source-relative
	// slash-separated path rel. A nil Prune skips the base names in
	// PruneDirs.
	Prune func(rel string) bool
}

// Copy copies the tree rooted at src into dst, which must already exist.
//
// Directories the Copier prunes are not descended into. An entry that no longer
// exists when Copy reaches it is recorded in Result.Vanished and skipped; every
// other error is returned. Symlinks and other irregular files are not copied.
func (c Copier) Copy(src, dst string) (Result, error) {
	cp := &copier{src: src, dst: dst, prune: c.Prune, readDir: os.ReadDir}
	err := cp.dir(".")
	sort.Strings(cp.res.Pruned)
	sort.Strings(cp.res.Vanished)
	return cp.res, err
}

// Copy copies the tree rooted at src into dst, pruning the base names in
// PruneDirs and the directories Scratch reports. It is the module-root copy,
// equivalent to Copier{}.Copy.
func Copy(src, dst string) (Result, error) {
	return Copier{}.Copy(src, dst)
}

type copier struct {
	src   string
	dst   string
	prune func(rel string) bool
	res   Result

	// readDir is a seam so that a test can inject an entry that does not
	// exist on disk. A vanished entry is otherwise reachable only by
	// racing a live writer, which is not a property a test should have to
	// reproduce to assert.
	readDir func(string) ([]fs.DirEntry, error)
}

func (c *copier) dir(rel string) error {
	entries, err := c.readDir(filepath.Join(c.src, rel))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			c.res.Vanished = append(c.res.Vanished, rel)
			return nil
		}
		return err
	}
	for _, e := range entries {
		childRel := filepath.Join(rel, e.Name())
		if rel == "." {
			childRel = e.Name()
		}
		if e.IsDir() {
			if c.pruned(childRel) {
				c.res.Pruned = append(c.res.Pruned, childRel)
				continue
			}
			if err := os.MkdirAll(filepath.Join(c.dst, childRel), 0o755); err != nil {
				return err
			}
			if err := c.dir(childRel); err != nil {
				return err
			}
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		if err := c.file(childRel); err != nil {
			return err
		}
	}
	return nil
}

func (c *copier) file(rel string) error {
	in, err := os.Open(filepath.Join(c.src, rel))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			c.res.Vanished = append(c.res.Vanished, rel)
			return nil
		}
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(c.dst, rel), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// pruned reports whether the directory at source-relative path rel is skipped.
// A copier built without a prune rule uses the module-root one, so an internal
// test that constructs a copier directly gets Copy's behaviour.
func (c *copier) pruned(rel string) bool {
	rel = filepath.ToSlash(rel)
	if c.prune == nil {
		return slices.Contains(PruneDirs, path.Base(rel)) || Scratch(rel)
	}
	return c.prune(rel)
}

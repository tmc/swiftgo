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
	"path/filepath"
	"slices"
	"sort"
)

// PruneDirs are the directory base names Copy does not descend into.
//
// It matches the skip lists in swiftgen's drift and manifest gates and in
// internal/census: .git and the excluded scratch areas hold no source the
// copies need, testdata holds the generator's own scratch packages, and
// .claude/worktrees holds a half-finished copy of every generated package per
// concurrent workflow.
var PruneDirs = []string{".git", ".claude", "scratch", "testdata", "node_modules"}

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

// Copy copies the tree rooted at src into dst, which must already exist.
//
// Directories named in PruneDirs are not descended into. An entry that no
// longer exists when Copy reaches it is recorded in Result.Vanished and
// skipped; every other error is returned. Symlinks and other irregular files
// are not copied.
func Copy(src, dst string) (Result, error) {
	c := &copier{src: src, dst: dst, readDir: os.ReadDir}
	err := c.dir(".")
	sort.Strings(c.res.Pruned)
	sort.Strings(c.res.Vanished)
	return c.res, err
}

type copier struct {
	src string
	dst string
	res Result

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
			if pruned(e.Name()) {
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

func pruned(name string) bool {
	return slices.Contains(PruneDirs, name)
}

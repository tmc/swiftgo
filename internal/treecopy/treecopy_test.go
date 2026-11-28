package treecopy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// write creates path under root with the given contents, making parents.
func write(t *testing.T, root, path, contents string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

// synthetic builds a tree shaped like the module root: source the copy must
// carry, and the five volatile regions it must not.
func synthetic(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/x\n")
	write(t, root, "swiftarray/a.go", "package swiftarray\n")
	write(t, root, "swiftarray/testdata/fixture/f.go", "package fixture\n")
	write(t, root, ".git/HEAD", "ref: refs/heads/main\n")
	write(t, root, "scratch/x", "scratch\n")
	write(t, root, ".claude/worktrees/w/y.go", "package w\n")
	write(t, root, "node_modules/m/i.js", "//\n")
	return root
}

// TestCopyPrunesVolatileDirs is the tooth for the prune list. Deleting an entry
// from PruneDirs must redden it.
func TestCopyPrunesVolatileDirs(t *testing.T) {
	src := synthetic(t)
	dst := t.TempDir()

	res, err := Copy(src, dst)
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}

	// The control. It is asserted first and separately from the prune
	// assertions so that a mutation disabling the copy altogether reddens
	// HERE, naming a broken copy, rather than reddening the prune checks
	// and reading as "the prune works". The two failures are different
	// defects and the tooth has to be able to tell them apart.
	for _, want := range []string{"go.mod", "swiftarray/a.go"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(want))); err != nil {
			t.Fatalf("control: %s did not survive the copy, so this test cannot "+
				"say anything about pruning: %v", want, err)
		}
	}

	// The sites are listed here INDEPENDENTLY of PruneDirs, and deliberately
	// not derived from it. Ranging over PruneDirs would mean that deleting an
	// entry from it also deletes the assertion that would have caught the
	// deletion, and the tooth would pass its own mutation. testdata is nested
	// so the prune is proved to match a base name at any depth.
	sites := []string{".git", ".claude", "scratch", "swiftarray/testdata", "node_modules"}
	for _, found := range sites {
		_, err := os.Stat(filepath.Join(dst, filepath.FromSlash(found)))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s survived the copy (stat err %v); the copier is the "+
				"reader that walks into a region live writers churn", found, err)
		}
	}

	// Separately, and without weakening anything above: every name in
	// PruneDirs must have a site in the synthetic tree, so a prune entry
	// added later cannot go unexercised.
	for _, dir := range PruneDirs {
		var covered bool
		for _, s := range sites {
			if filepath.Base(s) == dir {
				covered = true
			}
		}
		if !covered {
			t.Errorf("PruneDirs has %q with no site in the synthetic tree, so "+
				"nothing here exercises it", dir)
		}
	}

	if len(res.Pruned) == 0 {
		t.Error("Result.Pruned is empty; a prune nobody can see is how a copy " +
			"becomes vacuous without anything failing")
	}
}

// TestCopyToleratesVanishedEntry is the tooth for ENOENT tolerance. Turning the
// fs.ErrNotExist branch back into `return err` must redden it.
//
// The vanished entry is injected through the readDir seam rather than raced on
// disk: a tooth that has to win a race to fail is a tooth that passes when the
// machine is busy.
func TestCopyToleratesVanishedEntry(t *testing.T) {
	src := t.TempDir()
	write(t, src, "real1.go", "package p\n")
	write(t, src, "real2.go", "package p\n")
	dst := t.TempDir()

	c := &copier{src: src, dst: dst}
	c.readDir = func(dir string) ([]fs.DirEntry, error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		return append(entries, vanishedEntry{}), nil
	}

	if err := c.dir("."); err != nil {
		t.Fatalf("a vanished entry failed the copy: %v", err)
	}
	for _, want := range []string{"real1.go", "real2.go"} {
		if _, err := os.Stat(filepath.Join(dst, want)); err != nil {
			t.Fatalf("control: %s did not survive a copy that skipped one "+
				"vanished entry: %v", want, err)
		}
	}
	if len(c.res.Vanished) != 1 {
		t.Errorf("Vanished = %v, want exactly the one injected entry", c.res.Vanished)
	}
}

// TestCopyToleratesVanishedDir covers the OTHER ENOENT branch. A directory that
// disappears after its parent was read is a different code path from a
// disappearing file, and a single tooth over the file path leaves the directory
// path free to regress: the first version of this test asserted only the file
// branch, and the mutation turning the directory branch into `return err`
// survived it.
func TestCopyToleratesVanishedDir(t *testing.T) {
	src := t.TempDir()
	write(t, src, "real.go", "package p\n")
	dst := t.TempDir()

	c := &copier{src: src, dst: dst}
	c.readDir = func(dir string) ([]fs.DirEntry, error) {
		if filepath.Base(dir) == "vanished" {
			return nil, fs.ErrNotExist
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		return append(entries, vanishedDir{}), nil
	}

	if err := c.dir("."); err != nil {
		t.Fatalf("a vanished directory failed the copy: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "real.go")); err != nil {
		t.Fatalf("control: real.go did not survive a copy that skipped one "+
			"vanished directory: %v", err)
	}
	if len(c.res.Vanished) != 1 {
		t.Errorf("Vanished = %v, want exactly the one vanished directory", c.res.Vanished)
	}
}

// TestCopySurfacesRealErrors is the control for the tooth above. Without it,
// the mutation "swallow every error, not just ErrNotExist" passes
// TestCopyToleratesVanishedEntry.
func TestCopySurfacesRealErrors(t *testing.T) {
	src := t.TempDir()
	write(t, src, "a.go", "package p\n")
	dst := t.TempDir()

	want := errors.New("injected read failure")
	c := &copier{src: src, dst: dst}
	c.readDir = func(string) ([]fs.DirEntry, error) { return nil, want }

	err := c.dir(".")
	if !errors.Is(err, want) {
		t.Fatalf("c.dir returned %v, want the injected error surfaced; a copier "+
			"that swallows every error reports a vacuous copy as a good one", err)
	}
}

// vanishedEntry names a file that is not on disk.
type vanishedEntry struct{}

func (vanishedEntry) Name() string               { return "vanished.go" }
func (vanishedEntry) IsDir() bool                { return false }
func (vanishedEntry) Type() fs.FileMode          { return 0 }
func (vanishedEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

// vanishedDir names a directory that is not on disk.
type vanishedDir struct{}

func (vanishedDir) Name() string               { return "vanished" }
func (vanishedDir) IsDir() bool                { return true }
func (vanishedDir) Type() fs.FileMode          { return fs.ModeDir }
func (vanishedDir) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

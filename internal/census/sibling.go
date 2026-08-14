package census

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SiblingRepo returns the path of the tmc/swiftui sibling checkout. The
// default is the swiftui directory next to the swiftgo module root; the
// SWIFTUI_SIBLING_REPO environment variable overrides it.
func SiblingRepo() (string, error) {
	if p := os.Getenv("SWIFTUI_SIBLING_REPO"); p != "" {
		return p, nil
	}
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	repo := filepath.Join(filepath.Dir(root), "swiftui")
	if _, err := os.Stat(repo); err != nil {
		return "", fmt.Errorf("sibling repo %s not found (set SWIFTUI_SIBLING_REPO): %w", repo, err)
	}
	return repo, nil
}

// moduleRoot finds the swiftgo module root by walking up from the working
// directory to the go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod found above %s", dir)
		}
		dir = parent
	}
}

// VerifyFrozenCommit confirms the sibling repo contains the frozen commit, so
// the census is reproducible from the object store.
func VerifyFrozenCommit(repo string) error {
	cmd := exec.Command("git", "-C", repo, "cat-file", "-e", FrozenCommit+"^{commit}")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("frozen commit %s absent from %s: %v: %s", FrozenCommit, repo, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// MaterializeFrozenTree writes the committed tree at FrozenCommit into dst
// with git archive. The census is a function of the committed tree, so a
// dirty sibling worktree cannot change the numbers.
func MaterializeFrozenTree(repo, dst string) error {
	if err := VerifyFrozenCommit(repo); err != nil {
		return err
	}
	cmd := exec.Command("git", "-C", repo, "archive", "--format=tar", FrozenCommit)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	if err := untar(&buf, dst); err != nil {
		return fmt.Errorf("extract frozen tree: %w", err)
	}
	return nil
}

// untar extracts a tar stream into dst.
func untar(r io.Reader, dst string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		// git archive emits a global PAX header entry; skip it.
		if hdr.Typeflag == tar.TypeXGlobalHeader || hdr.Name == "pax_global_header" {
			continue
		}
		path := filepath.Join(dst, filepath.FromSlash(hdr.Name))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, path); err != nil {
				return err
			}
		}
	}
}

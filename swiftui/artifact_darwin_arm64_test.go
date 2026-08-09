//go:build darwin && arm64 && cgo

package swiftui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const artifactMutationMarker = "swiftgo v2 consumer artifact mutation active"

func TestConsumerArtifact(t *testing.T) {
	err := buildConsumerArtifact()
	if err != nil {
		if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION") == "1" {
			fmt.Fprintln(os.Stderr, artifactMutationMarker)
			os.Exit(1)
		}
		t.Fatal(err)
	}
	if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION") == "1" {
		t.Fatal("consumer artifact mutation unexpectedly passed")
	}
}

func TestConsumerArtifactMutation(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestConsumerArtifact$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_ARTIFACT_MUTATION=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte(artifactMutationMarker)) {
		t.Fatalf("consumer artifact mutation: %v: %s", err, out)
	}
}

func buildConsumerArtifact() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-consumer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	root, err := filepath.Abs("..")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/swiftui-consumer\n\ngo 1.25.0\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => "+root+"\n"), 0o644); err != nil {
		return err
	}
	source := "package main\n\nimport (\n\t\"github.com/tmc/swiftgo/swiftui\"\n)\n\nfunc main() {\n\tif err := swiftui.Run(func(app *swiftui.App) error {\n\t\tv, err := app.Text(\"consumer\")\n\t\tif err != nil { return err }\n\t\treturn v.Close()\n\t}); err != nil { panic(err) }\n}\n"
	if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION") == "1" {
		source += "// libSwiftUIBridge.dylib\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o644); err != nil {
		return err
	}
	binary := filepath.Join(dir, "consumer")
	cmd := exec.Command("go", "build", "-x", "-o", binary, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	build, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build consumer: %w: %s", err, build)
	}
	if err := auditConsumer(dir, binary, build); err != nil {
		return err
	}
	run := exec.Command(binary)
	run.Env = append(os.Environ(), "DYLD_PRINT_LIBRARIES=1")
	out, err := run.CombinedOutput()
	if err != nil {
		return fmt.Errorf("run consumer: %w: %s", err, out)
	}
	if !bytes.Contains(out, []byte("SwiftUI.framework/")) {
		return fmt.Errorf("consumer loader trace did not observe stock SwiftUI: %s", out)
	}
	if err := forbid("consumer loader trace", out); err != nil {
		return err
	}
	return nil
}

func auditConsumer(dir, binary string, build []byte) error {
	if err := forbid("build trace", build); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "consumer" || entry.Name() == "go.mod" || entry.Name() == "main.go" {
			continue
		}
		return fmt.Errorf("consumer created unexpected artifact %q", entry.Name())
	}
	mainSource, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		return err
	}
	if err := forbid("consumer source", mainSource); err != nil {
		return err
	}
	links, err := exec.Command("otool", "-L", binary).CombinedOutput()
	if err != nil {
		return fmt.Errorf("inspect consumer links: %w: %s", err, links)
	}
	if err := forbid("consumer links", links); err != nil {
		return err
	}
	return auditPackageSources()
}

func auditPackageSources() error {
	files, err := filepath.Glob("*.go")
	if err != nil {
		return err
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err := forbid(file, b); err != nil {
			return err
		}
	}
	return nil
}

func forbid(where string, b []byte) error {
	for _, word := range []string{"SwiftUIBridge", "swift build", "@_cdecl"} {
		if bytes.Contains(b, []byte(word)) {
			return fmt.Errorf("%s contains forbidden %q", where, word)
		}
	}
	return nil
}

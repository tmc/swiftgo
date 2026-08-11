//go:build darwin && arm64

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
		if stage := os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION_STAGE"); stage != "" {
			fmt.Fprintf(os.Stderr, "%s: %s: %v\n", artifactMutationMarker, stage, err)
			os.Exit(1)
		}
		t.Fatal(err)
	}
	if stage := os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION_STAGE"); stage != "" {
		t.Fatal("consumer artifact mutation unexpectedly passed")
	}
}

func TestConsumerArtifactMutation(t *testing.T) {
	for _, stage := range []string{"consumer source", "build trace", "consumer links", "consumer loader trace"} {
		t.Run(stage, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestConsumerArtifact$", "-test.timeout=30s")
			cmd.Env = append(os.Environ(), "SWIFTUI_V2_ARTIFACT_MUTATION_STAGE="+stage)
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte(artifactMutationMarker+": "+stage+":")) || !bytes.Contains(out, []byte(stage+" contains forbidden")) {
				t.Fatalf("consumer artifact mutation: %v: %s", err, out)
			}
		})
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
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/swiftui-consumer\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => "+root+"\n"), 0o644); err != nil {
		return err
	}
	if goSum, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "go.sum"), goSum, 0o644)
	}
	source := "package main\n\nimport (\n\t\"github.com/tmc/swiftgo/swiftui\"\n)\n\nvar artifactMutation string\n\nfunc main() {\n\tif err := swiftui.Run(func(app *swiftui.App) error {\n\t\tv, err := app.Text(\"consumer\")\n\t\tif err != nil { return err }\n\t\treturn v.Close()\n\t}); err != nil { panic(err) }\n}\n"
	if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION_STAGE") == "consumer source" {
		source += "// libSwiftUIBridge.dylib\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o644); err != nil {
		return err
	}
	binary := filepath.Join(dir, "consumer")
	args := []string{"build", "-x", "-o", binary}
	if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION_STAGE") == "build trace" {
		args = append(args, "-ldflags=-X=main.artifactMutation=SwiftUIBridge")
	}
	args = append(args, ".")
	cmd := exec.Command("go", args...)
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
		if entry.IsDir() || entry.Name() == "consumer" || entry.Name() == "go.mod" || entry.Name() == "go.sum" || entry.Name() == "main.go" {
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
	for _, dir := range []string{".", "../internal/dl", "../swiftcall", "../swiftruntime", "../swiftstring"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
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
	}
	return nil
}

func forbid(where string, b []byte) error {
	words := []string{"SwiftUIBridge", "swift build", "@_cdecl"}
	if word := artifactMutationWord(where); word != "" {
		words = append(words, word)
	}
	for _, word := range words {
		if bytes.Contains(b, []byte(word)) {
			return fmt.Errorf("%s contains forbidden %q", where, word)
		}
	}
	return nil
}

func artifactMutationWord(where string) string {
	if os.Getenv("SWIFTUI_V2_ARTIFACT_MUTATION_STAGE") != where {
		return ""
	}
	if where == "consumer loader trace" {
		return "/usr/lib/swift/libswiftCore.dylib"
	}
	if where == "build trace" {
		return ""
	}
	if where == "consumer links" {
		return "/usr/lib/libSystem.B.dylib"
	}
	return "AppKit"
}

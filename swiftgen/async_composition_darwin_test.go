//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

//go:embed testdata/asynccomposition/handshake_test.go
var asyncCompositionGate []byte

func TestGeneratedAsyncComposition(t *testing.T) {
	dir, err := fixture.BuildAs("asyncprobe", filepath.Join("..", "swiftcall", "testdata", "async_handshake.swift"), "-language-mode", "5")
	if err != nil {
		fixture.SkipOrFail(t, "async composition fixture: %v", err)
		return
	}
	lib := filepath.Join(dir, "libasyncprobe.dylib")
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "asyncprobe.swiftinterface"), "asyncprobe")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "asyncprobe"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(lib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{Module: "asyncprobe", Library: lib, Header: parsed.Header, MinimumMacOS: "26.0", Decls: parsed.Decls, Probe: probe, AsyncFuncs: []string{"suspended", "ready", "resume"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"Suspended": true, "Ready": true, "Resume": true}
	for _, b := range res.Bound {
		if !want[b.GoName] {
			t.Fatalf("unexpected binding %s", b.GoName)
		}
		delete(want, b.GoName)
		t.Logf("binding %s: %s", b.GoName, b.Symbol)
	}
	if len(want) != 0 || len(res.Refused) != 0 {
		t.Fatalf("missing bindings %v; refusals %v", want, res.Refused)
	}
	for _, cgo := range []string{"0", "1"} {
		for _, tt := range []struct {
			name, replacement, failure string
		}{
			{"positive", "", ""},
			{"null", "args = append(args, uintptr(a + 0))", ""},
			{"argument", "args = append(args, uintptr(a + 1))", "resumed result ="},
			{"cleanup", "", "injected failure before resume"},
		} {
			t.Run("cgo"+cgo+"/"+tt.name, func(t *testing.T) {
				files := make(map[string][]byte)
				changed := 0
				for name, data := range res.Files {
					// The generated scalar differential cannot drive a three-call handshake.
					if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
						continue
					}
					if tt.replacement != "" {
						const needle = "args = append(args, uintptr(a))"
						changed += bytes.Count(data, []byte(needle))
						data = bytes.ReplaceAll(data, []byte(needle), []byte(tt.replacement))
					}
					files[name] = data
				}
				if tt.replacement != "" && changed != 1 {
					t.Fatalf("argument mutation matched %d spans, want 1", changed)
				}
				gate := asyncCompositionGate
				if tt.name == "cleanup" {
					const beforeResume = "if got, err := lib.Resume(ctx); err != nil || got != 1 {"
					if bytes.Count(gate, []byte(beforeResume)) != 1 {
						t.Fatal("cleanup control did not match one resume")
					}
					gate = bytes.Replace(gate, []byte(beforeResume), []byte("t.Error(\"injected failure before resume\"); return\n"+beforeResume), 1)
				}
				files["handshake_test.go"] = gate
				outDir := writeGeneratedPackage(t, files)
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "go", "test", "-json", "-count=2", "-run", "^TestGeneratedActorHandshake$", "-timeout=45s", ".")
				cmd.Dir = outDir
				cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED="+cgo)
				out, runErr := cmd.CombinedOutput()
				t.Logf("generated consumer CGO_ENABLED=%s: %v\n%s", cgo, runErr, out)
				if ctx.Err() != nil {
					t.Fatal("generated consumer deadline exceeded")
				}
				var passes, failures, casePasses, caseFailures, skips, wrong int
				dec := json.NewDecoder(bytes.NewReader(out))
				for {
					var e struct{ Action, Test, Output string }
					if err := dec.Decode(&e); err == io.EOF {
						break
					} else if err != nil {
						t.Fatalf("decode consumer events: %v", err)
					}
					if e.Action == "skip" {
						skips++
					}
					if e.Test == "TestGeneratedActorHandshake" {
						if e.Action == "pass" {
							passes++
						}
						if e.Action == "fail" {
							failures++
						}
					}
					if strings.HasPrefix(e.Test, "TestGeneratedActorHandshake/") {
						if e.Action == "pass" {
							casePasses++
						}
						if e.Action == "fail" {
							caseFailures++
						}
					}
					if strings.Contains(e.Output, "handshake_test.go:") {
						if tt.failure == "" || !strings.Contains(e.Output, tt.failure) {
							t.Fatalf("unexpected consumer diagnostic: %s", e.Output)
						}
						wrong++
					}
					if strings.Contains(e.Output, "panic:") || strings.Contains(e.Output, "fatal error:") || strings.Contains(e.Output, "SIGSEGV") {
						t.Fatalf("consumer crashed: %s", e.Output)
					}
				}
				if skips != 0 {
					t.Fatalf("consumer skipped %d tests", skips)
				}
				if tt.failure != "" {
					exit, ok := runErr.(*exec.ExitError)
					if !ok || exit.ExitCode() != 1 || failures != 2 || caseFailures != 4 || wrong != 4 {
						t.Fatalf("mutant did not fail both repeated cases ordinarily: error=%v failures=%d wrong=%d", runErr, failures, wrong)
					}
				} else if runErr != nil || passes != 2 || casePasses != 4 || failures != 0 {
					t.Fatalf("consumer did not pass twice: error=%v passes=%d failures=%d", runErr, passes, failures)
				}
			})
		}
	}
}

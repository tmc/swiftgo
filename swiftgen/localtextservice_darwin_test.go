//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

const localTextConfigureIdentity = "localtextservice.LocalTextService.configure:=Swift.Int#false->Swift.Int"

func TestGeneratedLocalTextService(t *testing.T) {
	dir, err := fixture.BuildAs("localtextservice", filepath.Join("..", "example", "localtextservice", "service.swift"))
	if err != nil {
		fixture.SkipOrFail(t, "local text service fixture: %v", err)
		return
	}
	lib := filepath.Join(dir, "liblocaltextservice.dylib")
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "localtextservice.swiftinterface"), "localtextservice")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "localtextservice"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(lib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module:                  "localtextservice",
		Library:                 lib,
		Interface:               filepath.Join(dir, "localtextservice.swiftinterface"),
		Header:                  parsed.Header,
		MinimumMacOS:            "26.0",
		Decls:                   parsed.Decls,
		Probe:                   probe,
		AsyncFuncs:              []string{"serviceBegin", "serviceReady", "serviceResume"},
		NonFinalThrowingMethods: []string{localTextConfigureIdentity},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	replayGeneratedLocalTextService(t, &g, res)
	var install, configure, resume *Binding
	for i := range res.Bound {
		switch res.Bound[i].GoName {
		case "ServiceResume":
			resume = &res.Bound[i]
		}
	}
	for i := range res.Receivers {
		if res.Receivers[i].TypeName != "LocalTextService" {
			continue
		}
		for j := range res.Receivers[i].Methods {
			switch res.Receivers[i].Methods[j].GoName {
			case "InstallProgress":
				install = &Binding{ParamShapes: res.Receivers[i].Methods[j].ParamShapes}
			case "Configure":
				configure = &Binding{GoName: "Configure"}
			}
		}
	}
	if install == nil || len(install.ParamShapes) != 1 || install.ParamShapes[0].callbackFunc != "func(string)" {
		t.Fatalf("InstallProgress callback shape = %#v", install)
	}
	if configure == nil || resume == nil {
		t.Fatalf("missing Configure or ServiceResume binding: receivers=%#v bound=%#v", res.Receivers, res.Bound)
	}

	files := make(map[string][]byte)
	for name, data := range res.Files {
		if !strings.HasSuffix(name, "_test.go") {
			files[name] = data
		}
	}
	files["local_text_service_test.go"] = []byte(localTextServiceConsumer)
	runLocalTextServiceConsumer(t, files, "green", true, true)

	noOp := cloneCounterFiles(files)
	needle := "{\"" + resume.AsyncPointer + "\", &lib.afpServiceResume},"
	noOp["localtextservice.gen.go"] = []byte(mutateOnce(t, string(noOp["localtextservice.gen.go"]), needle, needle))
	runLocalTextServiceConsumer(t, noOp, "no-op", true, true)

	semantic := cloneCounterFiles(files)
	const alternate = "$s16localtextservice22serviceResumeAlternateSiyYaFTu"
	semantic["localtextservice.gen.go"] = []byte(mutateOnce(t, string(semantic["localtextservice.gen.go"]), needle,
		"{\""+alternate+"\", &lib.afpServiceResume},"))
	runLocalTextServiceConsumer(t, semantic, "semantic alternate", false, true)

	omitRelease := cloneCounterFiles(files)
	omitRelease["localtextservice.gen.go"] = []byte(mutateGenFunc(t, string(omitRelease["localtextservice.gen.go"]),
		"func (v *LocalTextService) Configure(a0 int) (int, error) {",
		"v.lib.runtime.ErrorRelease(result.Err)", "// ErrorRelease deliberately omitted."))
	runLocalTextServiceConsumer(t, omitRelease, "omitted error release", true, false)
}

func replayGeneratedLocalTextService(t *testing.T, g *Generator, res *Result) {
	t.Helper()
	man, err := g.Manifest(res)
	if err != nil {
		t.Fatal(err)
	}
	if len(man.AsyncFuncs) != 3 || len(man.NonFinalThrowingMethods) != 1 {
		t.Fatalf("manifest admissions = async %v throws %v", man.AsyncFuncs, man.NonFinalThrowingMethods)
	}
	out := t.TempDir()
	args := append([]string{"run", "../cmd/swiftgo"}, genArgs(man, man.Interface, out)...)
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay generated local text service: %v\n%s", err, output)
	}
	replayed, err := ReadManifest(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(replayed.AsyncFuncs, ",") != strings.Join(man.AsyncFuncs, ",") || strings.Join(replayed.NonFinalThrowingMethods, ",") != strings.Join(man.NonFinalThrowingMethods, ",") {
		t.Fatalf("replayed admissions = async %v throws %v, want async %v throws %v", replayed.AsyncFuncs, replayed.NonFinalThrowingMethods, man.AsyncFuncs, man.NonFinalThrowingMethods)
	}
}

type localTextReceipt struct {
	ConfiguredAfterError bool `json:"configured_after_error"`
	ErrorReleased        bool `json:"error_released"`
	PendingCompleted     bool `json:"pending_completed"`
	CallbackDestroyed    bool `json:"callback_destroyed"`
	ReceiverReleased     bool `json:"receiver_released"`
	Semantics            bool `json:"semantics"`
}

func runLocalTextServiceConsumer(t *testing.T, files map[string][]byte, arm string, wantSemantics, wantRelease bool) {
	t.Helper()
	dir := writeGeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^TestGeneratedLocalTextService$", "-timeout=30s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	t.Logf("generated local text service %s: %v\n%s", arm, err, out)

	var ran, passed, failed, skipped int
	var receipt localTextReceipt
	var haveReceipt bool
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var event struct{ Action, Test, Output string }
		if decodeErr := dec.Decode(&event); decodeErr == io.EOF {
			break
		} else if decodeErr != nil {
			t.Fatalf("decode %s consumer: %v\n%s", arm, decodeErr, out)
		}
		if event.Test == "TestGeneratedLocalTextService" {
			switch event.Action {
			case "run":
				ran++
			case "pass":
				passed++
			case "fail":
				failed++
			case "skip":
				skipped++
			}
		}
		if text, ok := strings.CutPrefix(strings.TrimSpace(event.Output), "LOCAL_TEXT_SERVICE_RECEIPT "); ok {
			if unmarshalErr := json.Unmarshal([]byte(text), &receipt); unmarshalErr != nil {
				t.Fatalf("decode %s receipt: %v\n%s", arm, unmarshalErr, out)
			}
			haveReceipt = true
		}
		if strings.Contains(event.Output, "panic:") || strings.Contains(event.Output, "fatal error:") || strings.Contains(event.Output, "SIGSEGV") {
			t.Fatalf("%s consumer is UNSCREENED: %q", arm, event.Output)
		}
	}
	if ran != 1 || skipped != 0 || !haveReceipt {
		t.Fatalf("%s consumer is UNSCREENED: ran=%d skipped=%d receipt=%t\n%s", arm, ran, skipped, haveReceipt, out)
	}
	if !receipt.ConfiguredAfterError || !receipt.PendingCompleted || !receipt.CallbackDestroyed || !receipt.ReceiverReleased {
		t.Fatalf("%s consumer did not complete work and cleanup: %#v\n%s", arm, receipt, out)
	}
	if wantSemantics && wantRelease {
		if err != nil || passed != 1 || failed != 0 || !receipt.Semantics || !receipt.ErrorReleased {
			t.Fatalf("%s consumer did not pass: err=%v passed=%d failed=%d receipt=%#v\n%s", arm, err, passed, failed, receipt, out)
		}
		return
	}
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || passed != 0 || failed != 1 || receipt.Semantics != wantSemantics || receipt.ErrorReleased != wantRelease {
		t.Fatalf("%s control did not finish with its expected assertion: err=%v passed=%d failed=%d receipt=%#v\n%s", arm, err, passed, failed, receipt, out)
	}
}

const localTextServiceConsumer = `package localtextservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftruntime"
)

type localTextReceipt struct {
	ConfiguredAfterError bool ` + "`json:\"configured_after_error\"`" + `
	ErrorReleased bool ` + "`json:\"error_released\"`" + `
	PendingCompleted bool ` + "`json:\"pending_completed\"`" + `
	CallbackDestroyed bool ` + "`json:\"callback_destroyed\"`" + `
	ReceiverReleased bool ` + "`json:\"receiver_released\"`" + `
	Semantics bool ` + "`json:\"semantics\"`" + `
}

func TestGeneratedLocalTextService(t *testing.T) {
	var r localTextReceipt
	defer func() { b, _ := json.Marshal(r); fmt.Printf("LOCAL_TEXT_SERVICE_RECEIPT %s\n", b) }()
	lib, err := Open(libraryPath)
	if err != nil { t.Error(err); return }
	beforeFailure, err := lib.ServiceFailureDeinitCount()
	if err != nil { t.Error(err); return }
	beforeService, err := lib.LocalTextServiceDeinitCount()
	if err != nil { t.Error(err); return }
	service, err := lib.NewLocalTextService()
	if err != nil { t.Error(err); return }
	if _, err := service.Configure(0); err == nil {
		t.Error("invalid configuration did not throw")
	} else {
		var thrown *swiftruntime.SwiftError
		if !errors.As(err, &thrown) || thrown.Ptr == 0 { t.Errorf("configuration error = %v", err) }
	}
	afterFailure, err := lib.ServiceFailureDeinitCount()
	if err != nil { t.Error(err); return }
	r.ErrorReleased = afterFailure == beforeFailure+1
	if !r.ErrorReleased { t.Errorf("failure deinits = %d, want %d", afterFailure, beforeFailure+1) }
	configured, err := service.Configure(1)
	r.ConfiguredAfterError = err == nil && configured == 3
	if !r.ConfiguredAfterError { t.Errorf("configure after error = %d, %v", configured, err) }
	var progress struct { sync.Mutex; values []string }
	callback, err := lib.NewCallbackStringVoid(func(s string) { progress.Lock(); progress.values = append(progress.values, s); progress.Unlock() })
	if err != nil { t.Error(err); return }
	if got, err := service.InstallProgress(callback); err != nil || got != 1 { t.Errorf("install progress = %d, %v", got, err); return }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resultc := make(chan struct { value int; err error }, 1)
	go func() { value, err := lib.ServiceBegin(ctx, 5); resultc <- struct { value int; err error }{value, err} }()
	for {
		ready, err := lib.ServiceReady(ctx)
		if err != nil { t.Error(err); return }
		if ready == 1 { break }
		select { case <-ctx.Done(): t.Error(ctx.Err()); return; case <-time.After(time.Millisecond): }
	}
	if got, err := lib.ServiceResume(ctx); err != nil || got != 1 { t.Errorf("resume = %d, %v", got, err); return }
	completed := <-resultc
	if completed.err != nil { t.Error(completed.err); return }
	r.PendingCompleted = true
	if err := callback.Close(); err != nil { t.Error(err); return }
	if callback.Destroyed() { t.Error("callback destroyed while Swift held it") }
	if got, err := service.ClearProgress(); err != nil || got != 1 { t.Errorf("clear progress = %d, %v", got, err); return }
	r.CallbackDestroyed = callback.Destroyed()
	if !r.CallbackDestroyed { t.Error("callback not destroyed after clear") }
	if err := callback.Err(); err != nil { t.Error(err) }
	if err := service.Close(); err != nil { t.Error(err); return }
	afterService, err := lib.LocalTextServiceDeinitCount()
	if err != nil { t.Error(err); return }
	r.ReceiverReleased = afterService == beforeService+1
	if !r.ReceiverReleased { t.Errorf("service deinits = %d, want %d", afterService, beforeService+1) }
	progress.Lock()
	messages := append([]string(nil), progress.values...)
	progress.Unlock()
	r.Semantics = r.ConfiguredAfterError && r.PendingCompleted && r.CallbackDestroyed && r.ReceiverReleased && completed.value == 1508 && len(messages) == 2 && messages[0] == "load:SWIFTGO LOCAL SERVICE" && messages[1] == "transform:1508"
	if !r.Semantics { t.Errorf("result=%d progress=%q", completed.value, messages) }
}
`

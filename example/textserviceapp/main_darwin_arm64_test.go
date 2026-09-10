//go:build darwin && arm64 && textserviceapp

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/example/textserviceapp/generated/localtextservice"
	"github.com/tmc/swiftgo/example/textserviceapp/generated/textserviceui"
)

var serviceMain = make(chan func())

func TestMain(m *testing.M) {
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	for {
		select {
		case f := <-serviceMain:
			f()
		case code := <-result:
			os.Exit(code)
		}
	}
}

func serviceOnMain(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	serviceMain <- func() { defer close(done); f() }
	<-done
}

func TestTextServiceApp(t *testing.T) {
	serviceOnMain(t, func() {
		ui, err := textserviceui.Open("build/libtextserviceui.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer ui.Close()
		service, err := localtextservice.Open("build/liblocaltextservice.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		a, err := newApp(ui, service)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		if err := a.install(); err != nil {
			t.Fatal(err)
		}
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteInput("hé"); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteMode("utf8"); err != nil {
			t.Fatal(err)
		}
		if err := ui.TriggerServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(100); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		if got := a.getResult(); got != "utf8: 3 units, service score 1506" {
			t.Fatalf("result = %q", got)
		}
		if got, err := ui.ServiceAppRefreshCount(); err != nil || got == 0 {
			t.Fatalf("refresh count = %d, %v", got, err)
		}
		fmt.Println(`TEXT_SERVICE_APP_RECEIPT {"status":"PASS","controls":["textfield","picker","button","result"],"service":"PASS","reopen":"UNMEASURED","ui_input":"UNMEASURED"}`)
	})
}

func TestTextServiceAppPendingClose(t *testing.T) {
	serviceOnMain(t, func() {
		ui, err := textserviceui.Open("build/libtextserviceui.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer ui.Close()
		service, err := localtextservice.Open("build/liblocaltextservice.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		a, err := newApp(ui, service)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		if err := a.install(); err != nil {
			t.Fatal(err)
		}
		a.mu.Lock()
		a.hold = true
		a.mu.Unlock()
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteInput("old"); err != nil {
			t.Fatal(err)
		}
		if err := ui.TriggerServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(25); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		a.mu.Lock()
		ready, resume, done := a.ready, a.resume, a.done
		a.mu.Unlock()
		select {
		case <-ready:
		case <-time.After(time.Second):
			t.Fatal("old request did not become ready")
		}
		resume <- struct{}{}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("old request did not complete")
		}
		closedResult := a.getResult()
		if closedResult == "scalars: 3 units, service score 1506" {
			t.Fatalf("old request completed before close: %q", closedResult)
		}
		if got := a.getResult(); got != closedResult {
			t.Fatalf("old completion updated closed window: %q, want %q", got, closedResult)
		}
		a.mu.Lock()
		a.hold = false
		a.mu.Unlock()
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteInput("new"); err != nil {
			t.Fatal(err)
		}
		if err := ui.TriggerServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(100); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		if got := a.getResult(); got != "scalars: 3 units, service score 1506" {
			t.Fatalf("reopened result = %q", got)
		}
	})
}

func TestTextServiceAppNativeNull(t *testing.T) {
	serviceOnMain(t, func() {
		ui, err := textserviceui.Open("build/libtextserviceui.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer ui.Close()
		service, err := localtextservice.Open("build/liblocaltextservice.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		a, err := newApp(ui, service)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		if err := a.install(); err != nil {
			t.Fatal(err)
		}
		if err := ui.InstallNull(); err != nil {
			t.Fatal(err)
		}
		a.mu.Lock()
		a.entries = 0
		a.mu.Unlock()
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteInput("ignored"); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteMode("utf8"); err != nil {
			t.Fatal(err)
		}
		if err := ui.TriggerServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(25); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		a.mu.Lock()
		entries, pending := a.entries, a.pending
		a.mu.Unlock()
		if entries != 0 || pending {
			t.Fatalf("native null entries=%d pending=%v", entries, pending)
		}
		if got := a.getResult(); got != "Ready" {
			t.Fatalf("native null changed result to %q", got)
		}
	})
}

func TestTextServiceAppHolderRepair(t *testing.T) {
	serviceOnMain(t, func() {
		ui, err := textserviceui.Open("build/libtextserviceui.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer ui.Close()
		service, err := localtextservice.Open("build/liblocaltextservice.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		a, err := newApp(ui, service)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		if err := a.install(); err != nil {
			t.Fatal(err)
		}
		if err := ui.SetCallbackRetirementEnabled(false); err != nil {
			t.Fatal(err)
		}
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(25); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		for _, c := range a.callbacks {
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range a.setters {
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err := ui.ClearInput(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ClearMode(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ClearResult(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ClearRequest(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ClearClose(); err != nil {
			t.Fatal(err)
		}
		if a.callbacks[0].Destroyed() || a.setters[0].Destroyed() {
			t.Fatal("holder mutation did not retain callbacks")
		}
		if err := ui.SetCallbackRetirementEnabled(true); err != nil {
			t.Fatal(err)
		}
		if err := ui.RepairRetiredServiceCallbacks(); err != nil {
			t.Fatal(err)
		}
		for _, c := range a.callbacks {
			if !c.Destroyed() {
				t.Fatal("repair did not release getter")
			}
		}
		for _, c := range a.setters {
			if !c.Destroyed() {
				t.Fatal("repair did not release setter")
			}
		}
	})
}

// TestTextServiceAppSemanticChild is invoked only by the child classifier.
// The alternate action is ABI-valid but submits a different request, so this
// ordinary assertion must fail after the window and callback cleanup run.
func TestTextServiceAppSemanticChild(t *testing.T) {
	if os.Getenv("TEXTSERVICEAPP_ARM") != "semantic" {
		t.Skip("child arm only")
	}
	var actual string
	serviceOnMain(t, func() {
		ui, err := textserviceui.Open("build/libtextserviceui.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer ui.Close()
		service, err := localtextservice.Open("build/liblocaltextservice.dylib")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		a, err := newApp(ui, service)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		if err := a.install(); err != nil {
			t.Fatal(err)
		}
		a.activate()
		if err := ui.ShowServiceApp(); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteInput("hé"); err != nil {
			t.Fatal(err)
		}
		if err := ui.WriteMode("utf8"); err != nil {
			t.Fatal(err)
		}
		if err := ui.TriggerServiceAppAlternate(); err != nil {
			t.Fatal(err)
		}
		if err := ui.ScheduleCloseServiceApp(100); err != nil {
			t.Fatal(err)
		}
		if err := ui.RunServiceApp(); err != nil {
			t.Fatal(err)
		}
		actual = a.getResult()
	})
	if actual == "utf8: 3 units, service score 1506" {
		t.Fatal("alternate action did not change the result")
	}
	fmt.Printf("TEXT_SERVICE_APP_RECEIPT {\"arm\":\"semantic\",\"cleanup\":\"PASS\",\"actual\":%q}\n", actual)
	t.Fatal("semantic mismatch: alternate process action changed the service result")
}

type textServiceAppReceipt struct {
	Arm     string `json:"arm"`
	Cleanup string `json:"cleanup"`
	Actual  string `json:"actual"`
}

// TestTextServiceAppSemanticControl runs the ABI-valid alternate action in a
// fresh child process and requires strict JSON classification: the child must
// complete its window and callback cleanup, write a valid receipt, and fail an
// ordinary assertion. Crashes, build errors, skips, and timeouts are unscreened.
func TestTextServiceAppSemanticControl(t *testing.T) {
	if os.Getenv("TEXTSERVICEAPP_ARM") != "" {
		t.Skip("parent control only")
	}
	cmd := exec.Command("go", "test", "-tags=textserviceapp", "-json", "-count=1", "-run", "^TestTextServiceAppSemanticChild$", "-timeout=30s", ".")
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "TEXTSERVICEAPP_ARM=semantic")
	out, err := cmd.CombinedOutput()
	outcome, receipt := textServiceAppChildOutcome(out, err, "TestTextServiceAppSemanticChild")
	if outcome != "SEMANTIC-FAIL" {
		t.Fatalf("semantic child outcome = %s, want SEMANTIC-FAIL; err=%v, out:\n%s", outcome, err, out)
	}
	if receipt.Arm != "semantic" || receipt.Cleanup != "PASS" {
		t.Fatalf("semantic child receipt invalid: %+v", receipt)
	}
}

func textServiceAppChildOutcome(out []byte, err error, test string) (string, textServiceAppReceipt) {
	dec := json.NewDecoder(bytes.NewReader(out))
	runs, finishes := 0, 0
	result, packageResult := "", ""
	mismatch := false
	var receipt textServiceAppReceipt
	foundReceipt := false

	for {
		var event struct {
			Action, Test, Output string
		}
		if err := dec.Decode(&event); err != nil {
			if err != io.EOF {
				return "UNSCREENED", textServiceAppReceipt{}
			}
			break
		}
		for _, marker := range []string{"panic:", "fatal error:", "SIGSEGV", "SIGBUS", "SIGABRT", "test timed out", "[build failed]", "[setup failed]"} {
			if strings.Contains(event.Output, marker) {
				return "UNSCREENED", textServiceAppReceipt{}
			}
		}
		if event.Test == "" && (event.Action == "pass" || event.Action == "fail") {
			packageResult = event.Action
		}
		if event.Test != test {
			continue
		}
		switch event.Action {
		case "run":
			runs++
		case "pass", "fail", "skip":
			finishes++
			result = event.Action
		case "output":
			if strings.Contains(event.Output, "semantic mismatch:") {
				mismatch = true
			}
			if at := strings.Index(event.Output, "TEXT_SERVICE_APP_RECEIPT "); at >= 0 {
				if foundReceipt {
					// Duplicate receipt detected: reject semantic qualification
					return "UNSCREENED", textServiceAppReceipt{}
				}
				text := event.Output[at+len("TEXT_SERVICE_APP_RECEIPT "):]
				text, _, _ = strings.Cut(text, "\n")
				text, _, _ = strings.Cut(text, `\n`)
				if json.Unmarshal([]byte(text), &receipt) == nil {
					foundReceipt = true
				}
			}
		}
	}
	if runs != 1 || finishes != 1 || !foundReceipt {
		return "UNSCREENED", textServiceAppReceipt{}
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && result == "fail" && packageResult == "fail" && mismatch && receipt.Cleanup == "PASS" {
		return "SEMANTIC-FAIL", receipt
	}
	return "UNSCREENED", receipt
}

func TestTextServiceAppOutcome_DuplicateReceiptRejected(t *testing.T) {
	type event struct {
		Action string `json:"Action,omitempty"`
		Test   string `json:"Test,omitempty"`
		Output string `json:"Output,omitempty"`
	}
	enc := func(events []event) []byte {
		var buf bytes.Buffer
		for _, e := range events {
			b, _ := json.Marshal(e)
			buf.Write(b)
			buf.WriteByte('\n')
		}
		return buf.Bytes()
	}

	validReceipt := `{"arm":"semantic","cleanup":"PASS","actual":"modified"}`
	cmd := exec.Command("sh", "-c", "exit 1")
	exitErr := cmd.Run()

	// 1. Verify duplicate receipt is rejected as UNSCREENED
	dupEvents := []event{
		{Action: "run", Test: "TestTextServiceAppSemanticChild"},
		{Action: "output", Test: "TestTextServiceAppSemanticChild", Output: "semantic mismatch: changed\n"},
		{Action: "output", Test: "TestTextServiceAppSemanticChild", Output: "TEXT_SERVICE_APP_RECEIPT " + validReceipt + "\n"},
		{Action: "output", Test: "TestTextServiceAppSemanticChild", Output: "TEXT_SERVICE_APP_RECEIPT " + validReceipt + "\n"},
		{Action: "fail", Test: "TestTextServiceAppSemanticChild"},
		{Action: "fail"},
	}
	outcomeDup, _ := textServiceAppChildOutcome(enc(dupEvents), exitErr, "TestTextServiceAppSemanticChild")
	if outcomeDup != "UNSCREENED" {
		t.Fatalf("outcome with duplicate receipt = %s, want UNSCREENED", outcomeDup)
	}

	// 2. Verify single valid receipt qualifies as SEMANTIC-FAIL
	singleEvents := []event{
		{Action: "run", Test: "TestTextServiceAppSemanticChild"},
		{Action: "output", Test: "TestTextServiceAppSemanticChild", Output: "semantic mismatch: changed\n"},
		{Action: "output", Test: "TestTextServiceAppSemanticChild", Output: "TEXT_SERVICE_APP_RECEIPT " + validReceipt + "\n"},
		{Action: "fail", Test: "TestTextServiceAppSemanticChild"},
		{Action: "fail"},
	}
	outcomeSingle, rec := textServiceAppChildOutcome(enc(singleEvents), exitErr, "TestTextServiceAppSemanticChild")
	if outcomeSingle != "SEMANTIC-FAIL" || rec.Cleanup != "PASS" {
		t.Fatalf("outcome with single valid receipt = %s, want SEMANTIC-FAIL; rec=%+v", outcomeSingle, rec)
	}
}


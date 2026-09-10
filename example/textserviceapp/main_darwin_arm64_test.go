//go:build darwin && arm64 && textserviceapp

package main

import (
	"fmt"
	"os"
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

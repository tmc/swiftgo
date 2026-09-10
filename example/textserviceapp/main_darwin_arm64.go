//go:build darwin && arm64 && textserviceapp

// Command textserviceapp runs a generated-binding SwiftUI text-analysis
// application backed by the generated local text service.
//
// Run ./build.sh before building this command. The SwiftUI helper owns its
// concrete Binding<String> adapters. Go owns application state and starts the
// service work after the Process action reaches its generated String setter.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/example/textserviceapp/generated/localtextservice"
	"github.com/tmc/swiftgo/example/textserviceapp/generated/textserviceui"
)

const requestSeparator = "\x1f"

var (
	pthreadMainNP func() int32
	startupErr    error
)

func init() {
	runtime.LockOSThread()
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		startupErr = fmt.Errorf("open libSystem: %w", err)
		return
	}
	purego.RegisterLibFunc(&pthreadMainNP, lib, "pthread_main_np")
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "textserviceapp:", err)
		os.Exit(1)
	}
}

func run() error {
	if startupErr != nil {
		return startupErr
	}
	if pthreadMainNP == nil || pthreadMainNP() == 0 {
		return errors.New("must start on the process main thread")
	}
	uiPath, servicePath, err := libraryPaths()
	if err != nil {
		return err
	}
	ui, err := textserviceui.Open(uiPath)
	if err != nil {
		return err
	}
	defer ui.Close()
	serviceLib, err := localtextservice.Open(servicePath)
	if err != nil {
		return err
	}
	defer serviceLib.Close()
	app, err := newApp(ui, serviceLib)
	if err != nil {
		return err
	}
	defer app.close()
	if err := app.install(); err != nil {
		return err
	}
	app.activate()
	if err := ui.ShowServiceApp(); err != nil {
		return err
	}
	if err := ui.RunServiceApp(); err != nil {
		return err
	}
	return app.waitClosed()
}

type app struct {
	ui       *textserviceui.Handle
	service  *localtextservice.Handle
	receiver *localtextservice.LocalTextService

	mu         sync.Mutex
	input      string
	mode       string
	result     string
	active     bool
	generation uint64
	pending    bool
	entries    int
	ready      chan struct{}
	resume     chan struct{}
	done       chan struct{}
	hold       bool
	progress   *localtextservice.CallbackStringVoid
	callbacks  []*textserviceui.CallbackString
	setters    []*textserviceui.CallbackStringVoid
}

func newApp(ui *textserviceui.Handle, service *localtextservice.Handle) (*app, error) {
	receiver, err := service.NewLocalTextService()
	if err != nil {
		return nil, err
	}
	if _, err := receiver.Configure(1); err != nil {
		_ = receiver.Close()
		return nil, fmt.Errorf("configure local text service: %w", err)
	}
	a := &app{ui: ui, service: service, receiver: receiver, input: "SwiftGo", mode: "scalars", result: "Ready"}
	a.progress, err = service.NewCallbackStringVoid(func(message string) { a.recordProgress(message) })
	if err != nil {
		_ = receiver.Close()
		return nil, err
	}
	if got, err := receiver.InstallProgress(a.progress); err != nil || got != 1 {
		_ = a.progress.Close()
		_ = receiver.Close()
		return nil, fmt.Errorf("install progress = %d, %w", got, err)
	}
	return a, nil
}

func (a *app) install() error {
	return a.installBinding(a.ui.InstallInput, func() string { return a.getInput() }, func(v string) { a.setInput(v) })
}

type installBinding func(*textserviceui.CallbackString, *textserviceui.CallbackStringVoid) error

func (a *app) installBinding(install installBinding, get func() string, set func(string)) error {
	g, err := a.ui.NewCallbackString(func() string { a.entry(); return get() })
	if err != nil {
		return err
	}
	s, err := a.ui.NewCallbackStringVoid(func(v string) { a.entry(); set(v) })
	if err != nil {
		_ = g.Close()
		return err
	}
	if err := install(g, s); err != nil {
		_ = g.Close()
		_ = s.Close()
		return err
	}
	a.callbacks = append(a.callbacks, g)
	a.setters = append(a.setters, s)
	if len(a.callbacks) == 1 {
		if err := a.installBinding(a.ui.InstallMode, func() string { return a.getMode() }, func(v string) { a.setMode(v) }); err != nil {
			return err
		}
		if err := a.installBinding(a.ui.InstallResult, func() string { return a.getResult() }, func(string) {}); err != nil {
			return err
		}
		if err := a.installBinding(a.ui.InstallRequest, func() string { return "" }, a.start); err != nil {
			return err
		}
		if err := a.installBinding(a.ui.InstallClose, func() string { return "" }, func(string) { a.deactivate() }); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) getInput() string  { a.mu.Lock(); defer a.mu.Unlock(); return a.input }
func (a *app) entry()            { a.mu.Lock(); a.entries++; a.mu.Unlock() }
func (a *app) setInput(v string) { a.mu.Lock(); a.input = v; a.mu.Unlock() }
func (a *app) getMode() string   { a.mu.Lock(); defer a.mu.Unlock(); return a.mode }
func (a *app) setMode(v string) {
	a.mu.Lock()
	if v == "utf8" {
		a.mode = v
	} else {
		a.mode = "scalars"
	}
	a.mu.Unlock()
}
func (a *app) getResult() string { a.mu.Lock(); defer a.mu.Unlock(); return a.result }

func (a *app) recordProgress(message string) {
	a.mu.Lock()
	if a.active {
		a.result = message
	}
	a.mu.Unlock()
}

func (a *app) start(request string) {
	parts := strings.SplitN(request, requestSeparator, 2)
	if len(parts) != 2 {
		return
	}
	mode, text := parts[0], parts[1]
	units := utf8.RuneCountInString(text)
	if mode == "utf8" {
		units = len(text)
	}
	a.mu.Lock()
	if !a.active || a.pending {
		a.mu.Unlock()
		return
	}
	a.pending = true
	generation := a.generation
	a.result = fmt.Sprintf("Working: %d %s units", units, mode)
	a.ready = make(chan struct{})
	a.resume = make(chan struct{})
	a.done = make(chan struct{})
	ready, resume, done := a.ready, a.resume, a.done
	hold := a.hold
	a.mu.Unlock()
	go a.process(generation, mode, units, ready, resume, done, hold)
}

func (a *app) process(generation uint64, mode string, units int, ready chan struct{}, resume <-chan struct{}, done chan<- struct{}, hold bool) {
	defer close(done)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resultc := make(chan struct {
		value int
		err   error
	}, 1)
	go func() {
		value, err := a.service.ServiceBegin(ctx, units)
		resultc <- struct {
			value int
			err   error
		}{value, err}
	}()
	for {
		value, err := a.service.ServiceReady(ctx)
		if err != nil || value == 1 {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Millisecond):
		}
	}
	close(ready)
	if hold {
		<-resume
	}
	if _, err := a.service.ServiceResume(ctx); err != nil {
		return
	}
	completed := <-resultc
	a.mu.Lock()
	current := a.active && a.generation == generation
	if current && completed.err == nil {
		a.result = fmt.Sprintf("%s: %d units, service score %d", mode, units, completed.value)
	}
	a.pending = false
	a.mu.Unlock()
	if current {
		_ = a.ui.ScheduleServiceAppRefresh()
	}
}

func (a *app) activate() {
	a.mu.Lock()
	a.active = true
	a.generation++
	a.mu.Unlock()
}

func (a *app) deactivate() {
	a.mu.Lock()
	if !a.active {
		a.mu.Unlock()
		return
	}
	a.active = false
	a.generation++
	a.mu.Unlock()
}

func (a *app) waitClosed() error { return nil }

func (a *app) close() {
	a.deactivate()
	a.mu.Lock()
	done := a.done
	resume := a.resume
	a.mu.Unlock()
	if resume != nil {
		select {
		case resume <- struct{}{}:
		default:
		}
	}
	if done != nil {
		<-done
	}
	if a.progress != nil {
		_, _ = a.receiver.ClearProgress()
		_ = a.progress.Close()
	}
	for _, c := range a.callbacks {
		_ = c.Close()
	}
	for _, c := range a.setters {
		_ = c.Close()
	}
	_ = a.ui.ClearInput()
	_ = a.ui.ClearMode()
	_ = a.ui.ClearResult()
	_ = a.ui.ClearRequest()
	_ = a.ui.ClearClose()
	_ = a.ui.DropRetiredServiceApp()
	_ = a.receiver.Close()
}

func libraryPaths() (string, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", "", fmt.Errorf("executable path: %w", err)
	}
	contents := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(filepath.Dir(exe)) == "MacOS" && filepath.Base(contents) == "Contents" {
		return filepath.Join(contents, "Resources", "libtextserviceui.dylib"), filepath.Join(contents, "Resources", "liblocaltextservice.dylib"), nil
	}
	return filepath.Join("build", "libtextserviceui.dylib"), filepath.Join("build", "liblocaltextservice.dylib"), nil
}

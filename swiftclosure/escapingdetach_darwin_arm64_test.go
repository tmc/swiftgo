//go:build darwin && arm64

package swiftclosure

import (
	"runtime"
	"sync"
	"testing"
	"weak"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// TestEscapingDetachSwiftARCLifecycle verifies Escaping.Detach hands ownership
// of the closure slot and Go callback to Swift ARC without premature revocation
// and reclaims the slot, context, and Go captures the instant Swift drops its
// final reference.
func TestEscapingDetachSwiftARCLifecycle(t *testing.T) {
	t.Run("RetainedBySwiftThenDetached", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()
		startRevoked := EscapingRevoked()

		type payload struct{ buf [1 << 20]byte }
		makeAndInstall := func() (*Escaping, weak.Pointer[payload]) {
			p := new(payload)
			p.buf[0] = 7
			wp := weak.Make(p)
			e := lendEscaping(t, func() int {
				return 40 + int(p.buf[0])
			})
			install(t, installASym, e)
			return e, wp
		}
		defer call0(t, clearASym)

		e, wp := makeAndInstall()
		box := e.Context()
		if box == 0 {
			t.Fatal("Context() == 0 before Detach")
		}
		if got := retainCount(t, box); got != 2 {
			t.Fatalf("retainCount before Detach = %d, want 2", got)
		}

		e.Detach()
		// Idempotent Detach and no-op Close after Detach.
		e.Detach()
		e.Close()

		if got := e.Context(); got != 0 {
			t.Fatalf("Context() after Detach = %#x, want 0", got)
		}
		if got := e.RetainContext(); got != 0 {
			t.Fatalf("RetainContext() after Detach = %#x, want 0", got)
		}
		if e.Destroyed() {
			t.Fatal("Destroyed() = true while Swift still retains closure")
		}
		if got := retainCount(t, box); got != 1 {
			t.Fatalf("retainCount after Detach = %d, want 1", got)
		}
		if got := EscapingLive(); got != startLive+1 {
			t.Fatalf("EscapingLive while Swift owns detached closure = %d, want %d", got, startLive+1)
		}

		// Swift invocations must still succeed (not revoked).
		if got := call0(t, callASym); got != 47 {
			t.Fatalf("c2aCallA after Detach = %d, want 47", got)
		}
		if got := EscapingRevoked(); got != startRevoked {
			t.Fatalf("EscapingRevoked advanced from %d to %d", startRevoked, got)
		}

		// Swift drops its last reference -> destroyContext fires and reclaims slot.
		call0(t, clearASym)

		if !e.Destroyed() {
			t.Fatal("Destroyed() = false after Swift dropped final reference")
		}
		if got := EscapingLive(); got != startLive {
			t.Fatalf("EscapingLive after Swift release = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("EscapingContextsLive after Swift release = %d, want %d", got, startCtx)
		}

		// Captured Go payload must be collectible even while e remains reachable.
		for range 8 {
			runtime.GC()
		}
		if wp.Value() != nil {
			t.Fatal("captured payload not collected after detached closure destroyed by Swift ARC")
		}
		runtime.KeepAlive(e)
	})

	t.Run("RetainContextThenDetachOwnedBindingInit", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()

		env := openEVEnv(t)
		state := "initial"
		getter, err := LendEscapingIndirectStringFunc(func() string { return state })
		if err != nil {
			t.Fatalf("LendEscapingIndirectStringFunc: %v", err)
		}
		setter, err := LendEscapingIndirectStringArgFunc(Borrow, func(v string) { state = v })
		if err != nil {
			getter.Close()
			t.Fatalf("LendEscapingIndirectStringArgFunc: %v", err)
		}

		// GenericBinding.init(get:set:) takes @owned closure contexts via RetainContext().
		b := env.newBinding(t, getter, setter)
		getter.Detach()
		setter.Detach()
		// Close after Detach must be a no-op (no premature revocation).
		getter.Close()
		setter.Close()

		if getter.Destroyed() || setter.Destroyed() {
			t.Fatal("detached binding closures destroyed while GenericBinding is still live")
		}
		env.callVoid(t, evInstallBindingASym, swiftcall.Int(uintptr(b.Pointer())))
		if err := b.Destroy(); err != nil {
			t.Fatalf("b.Destroy: %v", err)
		}
		defer env.callVoid(t, evClearBindingASym)

		if got := env.getString(t, evGetBindingASym); got != "initial" {
			t.Fatalf("get after Detach = %q, want initial", got)
		}
		env.setString(t, evSetBindingASym, "updated-via-swift-arc")
		if got := env.getString(t, evGetBindingASym); got != "updated-via-swift-arc" {
			t.Fatalf("get after set = %q, want updated-via-swift-arc", got)
		}

		// Swift drops its stored GenericBinding -> ARC destroys both closure contexts.
		env.callVoid(t, evClearBindingASym)
		if !getter.Destroyed() || !setter.Destroyed() {
			t.Fatalf("after clear: getter.Destroyed=%v setter.Destroyed=%v, want true/true",
				getter.Destroyed(), setter.Destroyed())
		}
		if got := EscapingLive(); got != startLive {
			t.Fatalf("EscapingLive = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
		}
	})

	t.Run("UnretainedDetachReclaimsImmediately", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()

		e := lendEscaping(t, func() int { return 1 })
		e.Detach()
		if !e.Destroyed() {
			t.Fatal("unretained Detach did not immediately destroy context")
		}
		if got := EscapingLive(); got != startLive {
			t.Fatalf("EscapingLive = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
		}
		e.Close()
		e.Detach()
	})

	t.Run("CloseThenDetachIsNoOp", func(t *testing.T) {
		startLive := EscapingLive()
		startCtx := EscapingContextsLive()

		e := lendEscaping(t, func() int { return 99 })
		install(t, installASym, e)
		defer call0(t, clearASym)

		e.Close()
		e.Detach() // must not double-release box while Swift still holds it
		if e.Destroyed() {
			t.Fatal("Close+Detach destroyed context still retained by Swift")
		}
		call0(t, clearASym)
		if !e.Destroyed() {
			t.Fatal("Destroyed() = false after Swift dropped closed closure")
		}
		if got := EscapingLive(); got != startLive {
			t.Fatalf("EscapingLive = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
		}
	})

	t.Run("WrappersAndNilReceivers", func(t *testing.T) {
		var (
			nilEsc    *Escaping
			nilStr    *EscapingString
			nilStrArg *EscapingStringArg
			zeroEsc   Escaping
			zeroStr   EscapingString
			zeroArg   EscapingStringArg
		)
		nilEsc.Detach()
		nilStr.Detach()
		nilStrArg.Detach()
		zeroEsc.Detach()
		zeroStr.Detach()
		zeroArg.Detach()

		startLive := EscapingLive()
		startCtx := EscapingContextsLive()

		es, err := LendEscapingStringFunc(func() string { return "hi" })
		if err != nil {
			t.Fatalf("LendEscapingStringFunc: %v", err)
		}
		es.Detach()
		if !es.Destroyed() || es.Context() != 0 {
			t.Fatal("EscapingString.Detach did not reclaim unretained context")
		}

		esa, err := LendEscapingStringArgFunc(func(string) {})
		if err != nil {
			t.Fatalf("LendEscapingStringArgFunc: %v", err)
		}
		esa.Detach()
		if !esa.Destroyed() || esa.Context() != 0 {
			t.Fatal("EscapingStringArg.Detach did not reclaim unretained context")
		}

		if got := EscapingLive(); got != startLive {
			t.Fatalf("EscapingLive = %d, want %d", got, startLive)
		}
		if got := EscapingContextsLive(); got != startCtx {
			t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
		}
	})
}

// TestEscapingDetachZeroLeakBalance verifies repeated Detach cycles leak zero
// Swift heap allocations, registry slots, or context entries.
func TestEscapingDetachZeroLeakBalance(t *testing.T) {
	startLive := EscapingLive()
	startCtx := EscapingContextsLive()

	installFn := escapingSym(t, installASym)
	callFn := escapingSym(t, callASym)
	clearFn := escapingSym(t, clearASym)
	defer call0(t, clearASym)

	balanced := func(n int) {
		for i := range n {
			v := i + 1
			e, err := LendEscapingIntFunc(func() int { return v })
			if err != nil {
				t.Fatalf("LendEscapingIntFunc: %v", err)
			}
			if _, err := swiftcall.Invoke(installFn, 0, 0, []swiftcall.Arg{
				swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
			}); err != nil {
				t.Fatalf("install: %v", err)
			}
			e.Detach()
			r, err := swiftcall.Invoke(callFn, 0, 0, nil)
			if err != nil {
				t.Fatalf("call: %v", err)
			}
			if int(r.R1) != v {
				t.Fatalf("call = %d, want %d", int(r.R1), v)
			}
			if _, err := swiftcall.Invoke(clearFn, 0, 0, nil); err != nil {
				t.Fatalf("clear: %v", err)
			}
		}
	}

	var leaked []swiftstring.String
	const longText = "detach balance control string past inline threshold"
	leaking := func(n int) {
		for range n {
			s, err := swiftstring.FromUTF8(longText)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			leaked = append(leaked, s)
		}
	}
	defer func() {
		for _, s := range leaked {
			_ = s.Release()
		}
	}()

	fixture.Balance(t, 400, balanced, leaking)

	if got := EscapingLive(); got != startLive {
		t.Fatalf("after Balance: EscapingLive = %d, want %d", got, startLive)
	}
	if got := EscapingContextsLive(); got != startCtx {
		t.Fatalf("after Balance: EscapingContextsLive = %d, want %d", got, startCtx)
	}
}

// TestEscapingDetachConcurrentRace exercises concurrent Detach, Close, Context,
// RetainContext, Destroyed, and Swift invocations/releases under -race.
func TestEscapingDetachConcurrentRace(t *testing.T) {
	startLive := EscapingLive()
	startCtx := EscapingContextsLive()

	for range 32 {
		e := lendEscaping(t, func() int { return 123 })
		box := e.RetainContext()
		if box == 0 {
			t.Fatal("RetainContext returned 0")
		}

		var wg sync.WaitGroup
		wg.Add(4)
		go func() {
			defer wg.Done()
			e.Detach()
		}()
		go func() {
			defer wg.Done()
			e.Close()
		}()
		go func() {
			defer wg.Done()
			_ = e.Context()
			_ = e.Destroyed()
			_ = e.Err()
		}()
		go func() {
			defer wg.Done()
			_ = invokeEscaping(box)
		}()
		wg.Wait()

		// Release the +1 reference from RetainContext above.
		swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(box)})
		if !e.Destroyed() {
			t.Fatal("Destroyed() = false after all references released")
		}
	}

	if got := EscapingLive(); got != startLive {
		t.Fatalf("EscapingLive = %d, want %d", got, startLive)
	}
	if got := EscapingContextsLive(); got != startCtx {
		t.Fatalf("EscapingContextsLive = %d, want %d", got, startCtx)
	}
}

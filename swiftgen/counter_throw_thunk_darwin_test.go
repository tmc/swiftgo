//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const counterBumpIdentity = "swiftfixture.Counter.bump:=Swift.Int#false:fail=Swift.Bool#false->Swift.Int"

// TestGeneratedCounterThrowThunk admits exactly Counter.bump through its
// exported dispatch thunk. The consumer is written against generated public
// Go only: it neither resolves the thunk itself nor makes a raw call.
func TestGeneratedCounterThrowThunk(t *testing.T) {
	res := generateCounterThunk(t)
	var counter *ReceiverBinding
	for i := range res.Receivers {
		if res.Receivers[i].TypeName == "Counter" {
			counter = &res.Receivers[i]
			break
		}
	}
	if counter == nil {
		t.Fatal("generated package has no Counter receiver")
	}
	if got := counter.Methods; len(got) != 1 || got[0].GoName != "Bump" || !got[0].Throws {
		t.Fatalf("Counter methods = %#v, want one throwing Bump", got)
	}
	if got := counter.Methods[0].Symbol; !strings.HasSuffix(got, "Tj") {
		t.Fatalf("Counter.Bump symbol = %q, want dispatch thunk", got)
	}

	generated := generatedCounterFiles(t, res)
	const thunk = "$s12swiftfixture7CounterC4bump_4failS2i_SbtKFTj"
	const alternate = "$s12swiftfixture7CounterC13alternateBump_4failS2i_SbtKFTj"
	if bytes.Count(generated["swiftfixture.gen.go"], []byte("Symbol: \""+thunk+"\"")) != 1 {
		t.Fatal("generated Counter.Bump plan does not contain exactly one exported thunk symbol")
	}

	// The positive arm and the no-op rewrite both complete all outcomes and
	// cleanup before their receipts. The no-op takes the same symbol-map rewrite
	// path as the semantic alternate.
	runCounterConsumer(t, generated, counterGreen)
	noOp := cloneCounterFiles(generated)
	noOp["swiftfixture.gen.go"] = []byte(mutateOnce(t, string(noOp["swiftfixture.gen.go"]),
		"{\""+thunk+"\", &lib.symCounterBump},", "{\""+thunk+"\", &lib.symCounterBump},"))
	runCounterConsumer(t, noOp, counterNoOp)

	semantic := cloneCounterFiles(generated)
	semantic["swiftfixture.gen.go"] = []byte(mutateOnce(t, string(semantic["swiftfixture.gen.go"]),
		"{\""+thunk+"\", &lib.symCounterBump},", "{\""+alternate+"\", &lib.symCounterBump},"))
	runCounterConsumer(t, semantic, counterSemanticAlternate)

	omitRelease := cloneCounterFiles(generated)
	omitRelease["swiftfixture.gen.go"] = []byte(mutateGenFunc(t, string(omitRelease["swiftfixture.gen.go"]),
		"func (v *Counter) Bump(a0 int, a1 bool) (int, error) {",
		"v.lib.runtime.ErrorRelease(result.Err)", "// ErrorRelease deliberately omitted."))
	runCounterConsumer(t, omitRelease, counterOmitErrorRelease)
}

func generateCounterThunk(t *testing.T) *Result {
	t.Helper()
	res, _ := generate(t)
	for _, refusal := range res.Refused {
		if refusal.Identity == counterBumpIdentity {
			t.Fatalf("Counter.bump stayed refused: %s", refusal.Reason)
		}
		if strings.Contains(refusal.Identity, "alternateBump") && !strings.Contains(refusal.Reason, "dispatch thunk") {
			t.Fatalf("alternateBump refusal = %q, want dispatch thunk", refusal.Reason)
		}
	}
	return res
}

func generatedCounterFiles(t *testing.T, res *Result) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	for name, data := range res.Files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		files[name] = data
	}
	files["counter_thunk_test.go"] = []byte(counterThunkConsumer)
	return files
}

func cloneCounterFiles(files map[string][]byte) map[string][]byte {
	clone := make(map[string][]byte, len(files))
	for name, data := range files {
		clone[name] = append([]byte(nil), data...)
	}
	return clone
}

type counterExpectation string

const (
	counterGreen             counterExpectation = "green"
	counterNoOp              counterExpectation = "no-op"
	counterSemanticAlternate counterExpectation = "semantic alternate"
	counterOmitErrorRelease  counterExpectation = "omitted error release"
)

type counterReceipt struct {
	Setup            bool `json:"setup"`
	Work             bool `json:"work"`
	Calls            bool `json:"calls"`
	ErrorReleased    bool `json:"error_released"`
	ReceiverReleased bool `json:"receiver_released"`
	Cleanup          bool `json:"cleanup"`
	Semantics        bool `json:"semantics"`
}

func runCounterConsumer(t *testing.T, files map[string][]byte, want counterExpectation) {
	t.Helper()
	dir := writeGeneratedPackage(t, files)
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^TestGeneratedCounterThunk$", "-timeout=30s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	t.Logf("generated Counter thunk %s: %v\n%s", want, err, out)

	var ran, passed, failed, skipped int
	var receipt counterReceipt
	var haveReceipt bool
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var event struct{ Action, Test, Output string }
		if decodeErr := dec.Decode(&event); decodeErr == io.EOF {
			break
		} else if decodeErr != nil {
			t.Fatalf("decode generated consumer: %v\n%s", decodeErr, out)
		}
		if event.Test == "TestGeneratedCounterThunk" {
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
		if text, ok := strings.CutPrefix(strings.TrimSpace(event.Output), "COUNTER_THUNK_RECEIPT "); ok {
			if unmarshalErr := json.Unmarshal([]byte(text), &receipt); unmarshalErr != nil {
				t.Fatalf("decode generated consumer receipt: %v\n%s", unmarshalErr, out)
			}
			haveReceipt = true
		}
		if strings.Contains(event.Output, "panic:") || strings.Contains(event.Output, "fatal error:") || strings.Contains(event.Output, "SIGSEGV") {
			t.Fatalf("generated consumer is UNSCREENED: crash output %q", event.Output)
		}
	}
	if skipped != 0 || ran != 1 || !haveReceipt {
		t.Fatalf("generated consumer is UNSCREENED: ran=%d skipped=%d receipt=%t\n%s", ran, skipped, haveReceipt, out)
	}
	if !receipt.Setup || !receipt.Work || !receipt.Calls || !receipt.ReceiverReleased || !receipt.Cleanup {
		t.Fatalf("generated consumer did not complete its work and cleanup: %#v\n%s", receipt, out)
	}
	switch want {
	case counterGreen, counterNoOp:
		if err != nil || passed != 1 || failed != 0 || !receipt.ErrorReleased || !receipt.Semantics {
			t.Fatalf("green consumer did not pass: err=%v passed=%d failed=%d receipt=%#v\n%s", err, passed, failed, receipt, out)
		}
	case counterSemanticAlternate:
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || failed != 1 || !receipt.ErrorReleased || receipt.Semantics {
			t.Fatalf("semantic alternate did not complete with an ordinary assertion: err=%v failed=%d receipt=%#v\n%s", err, failed, receipt, out)
		}
	case counterOmitErrorRelease:
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || failed != 1 || receipt.ErrorReleased || !receipt.Semantics {
			t.Fatalf("omitted error release did not complete with its lifetime observation: err=%v failed=%d receipt=%#v\n%s", err, failed, receipt, out)
		}
	default:
		t.Fatalf("unknown counter expectation %q", want)
	}
}

const counterThunkConsumer = `package swiftfixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type counterReceipt struct {
	Setup bool ` + "`json:\"setup\"`" + `
	Work bool ` + "`json:\"work\"`" + `
	Calls bool ` + "`json:\"calls\"`" + `
	ErrorReleased bool ` + "`json:\"error_released\"`" + `
	ReceiverReleased bool ` + "`json:\"receiver_released\"`" + `
	Cleanup bool ` + "`json:\"cleanup\"`" + `
	Semantics bool ` + "`json:\"semantics\"`" + `
}

func TestGeneratedCounterThunk(t *testing.T) {
	var r counterReceipt
	defer func() {
		b, err := json.Marshal(r)
		if err != nil { t.Error(err); return }
		fmt.Printf("COUNTER_THUNK_RECEIPT %s\n", b)
	}()
	lib, err := Open(libraryPath)
	if err != nil { t.Error(err); return }
	beforeCalls, err := lib.CounterBumpCallCount()
	if err != nil { t.Error(err); return }
	beforeDeinits, err := lib.CounterDeinitCount()
	if err != nil { t.Error(err); return }
	beforeErrorDeinits, err := lib.CounterErrorDeinitCount()
	if err != nil { t.Error(err); return }
	r.Setup = true
	v, err := lib.NewCounter()
	if err != nil { t.Error(err); return }
	got, normalErr := v.Bump(7, false)
	if normalErr != nil { t.Errorf("normal bump: %v", normalErr) }
	if got != 7 { t.Errorf("normal bump = %d, want 7", got) }
	_, thrownErr := v.Bump(0, true)
	if thrownErr == nil {
		t.Error("throwing bump returned nil error")
	} else {
		var thrown *swiftruntime.SwiftError
		if !errors.As(thrownErr, &thrown) || thrown.Ptr == 0 {
			t.Errorf("throwing bump error = %v, want non-nil *SwiftError", thrownErr)
		}
	}
	gotAfter, afterErr := v.Bump(2, false)
	if afterErr != nil { t.Errorf("after throw bump: %v", afterErr) }
	if gotAfter != 9 { t.Errorf("after throw bump = %d, want 9", gotAfter) }
	r.Work = normalErr == nil && thrownErr != nil && afterErr == nil
	r.Semantics = r.Work && got == 7 && gotAfter == 9
	afterCalls, err := lib.CounterBumpCallCount()
	if err != nil { t.Error(err); return }
	r.Calls = afterCalls == beforeCalls+3
	if !r.Calls { t.Errorf("Counter.bump calls = %d, want %d", afterCalls, beforeCalls+3) }
	afterErrorDeinits, err := lib.CounterErrorDeinitCount()
	if err != nil { t.Error(err); return }
	r.ErrorReleased = afterErrorDeinits == beforeErrorDeinits+1
	if !r.ErrorReleased { t.Errorf("CounterNSError deinits = %d, want %d", afterErrorDeinits, beforeErrorDeinits+1) }
	if err := v.Close(); err != nil { t.Error(err); return }
	r.Cleanup = true
	afterDeinits, err := lib.CounterDeinitCount()
	if err != nil { t.Error(err); return }
	r.ReceiverReleased = afterDeinits == beforeDeinits+1
	if !r.ReceiverReleased { t.Errorf("Counter deinits = %d, want %d", afterDeinits, beforeDeinits+1) }
	if _, err := v.Bump(1, false); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("Bump after Close = %v, want ErrClosed", err)
		r.Cleanup = false
	}
}
`

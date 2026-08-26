//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestGroupPassthrough(t *testing.T) {
	if os.Getenv("SWIFTUI_S2_GROUP_CHILD") != "1" {
		t.Skip("run by TestGroupPassthroughOracle and TestGroupPassthroughMutation")
	}
	wrongArity := os.Getenv("SWIFTUI_S2_GROUP_ARITY_WRONG") == "1"
	errPassthrough := errors.New("Group of two texts renders differently from the bare pair")
	errBlank := errors.New("Group of two texts renders identically to a single text")
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		newText := func(a *App, s string) *View {
			v, err := a.Text(s)
			if err != nil {
				t.Fatalf("text %s: %v", s, err)
			}
			return v
		}
		err := Run(func(a *App) error {
			// Bridge fixture inputs: bridge-produced children, array pinned
			// for the bridge call (see U1 double-boxing finding).
			b1 := s1OracleString(t, o.text, "G00", o)
			defer o.releaseView(t, b1)
			b2 := s1OracleString(t, o.text, "G01", o)
			defer o.releaseView(t, b2)
			kids := []uintptr{b1, b2}
			var kidsPin runtime.Pinner
			kidsPin.Pin(&kids[0])
			bridge := o.call(t, o.group, uintptr(unsafe.Pointer(&kids[0])), uintptr(len(kids)))
			kidsPin.Unpin()
			runtime.KeepAlive(kids)
			defer o.releaseView(t, bridge)

			grouped, err := a.Group(newText(a, "G00"), newText(a, "G01"))
			if err != nil {
				if !wrongArity {
					return err
				}
				t.Fatal("group construction failed unexpectedly")
			}
			if wrongArity {
				// CONTENT mutation: build a one-text Group against the
				// two-text comparators below; equality must fail.
				grouped, err = a.Group(newText(a, "G00"))
				if err != nil {
					return err
				}
			}

			groupBox := o.call(t, o.box, uintptr(grouped.pointer()))
			defer o.releaseView(t, groupBox)
			pngGroup := o.pngSize(t, groupBox, filepath.Join(dir, "group.png"), 256)

			// Bare pair: the folded TupleView of the same texts with no
			// container around it — the passthrough comparator.
			any, err := a.rt.TypeByMangledName(s1TypeAnyView)
			if err != nil {
				return err
			}
			view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
			if err != nil {
				return err
			}
			tuple, err := a.rt.TypeByMangledName("7SwiftUI9TupleViewVyAA03AnyD0V_AEtG")
			if err != nil {
				return err
			}
			tupleWitness, ok := tuple.Conformance(view)
			if !ok {
				return errors.New("TupleView does not conform to View")
			}
			barePair, err := a.fold(any, tuple, tupleWitness, []*View{newText(a, "G00"), newText(a, "G01")})
			if err != nil {
				return err
			}
			bareBox := o.call(t, o.box, uintptr(barePair.pointer()))
			defer o.releaseView(t, bareBox)
			pngBare := o.pngSize(t, bareBox, filepath.Join(dir, "bare.png"), 256)

			single, err := a.Group(newText(a, "G00"))
			if err != nil {
				return err
			}
			singleBox := o.call(t, o.box, uintptr(single.pointer()))
			defer o.releaseView(t, singleBox)
			pngSingle := o.pngSize(t, singleBox, filepath.Join(dir, "single.png"), 256)

			if !bytes.Equal(pngGroup, pngBare) {
				if wrongArity {
					// The one-text corruption was caught by the passthrough
					// comparator — this is the tooth biting.
					return errWrongAritySeen
				}
				return errPassthrough
			}
			if wrongArity {
				return errors.New("one-text Group passed the passthrough comparator")
			}
			if bytes.Equal(pngGroup, pngSingle) {
				return errBlank
			}
			if !bytes.Equal(pngGroup, o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256)) {
				return errors.New("direct and bridge Group differ")
			}
			return nil
		})
		marker := "swiftgo s2 Group passthrough oracle active"
		if wrongArity {
			marker = "swiftgo s2 Group wrong-arity mutation caught as expected"
		}
		if err != nil {
			if wrongArity && errors.Is(err, errWrongAritySeen) {
				fmt.Fprintln(os.Stderr, marker)
				os.Exit(1)
			}
			t.Fatalf("Group child: %v", err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

var errWrongAritySeen = errors.New("wrong-arity Group differential observed")

func TestGroupPassthroughOracle(t *testing.T) {
	groupChild(t, nil, "swiftgo s2 Group passthrough oracle active")
}

func TestGroupPassthroughMutation(t *testing.T) {
	groupChild(t, []string{"SWIFTUI_S2_GROUP_ARITY_WRONG=1"}, "swiftgo s2 Group wrong-arity mutation caught as expected")
}

func groupChild(t *testing.T, extra []string, marker string) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestGroupPassthrough$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_S2_GROUP_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	failed := err != nil
	if len(extra) > 0 {
		// Mutation must fail AND print the named catch marker.
		if !failed || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
			t.Fatalf("Group mutation child: %v: %s", err, out)
		}
		return
	}
	if failed || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Group oracle child: %v: %s", err, out)
	}
}

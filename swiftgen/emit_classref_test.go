package swiftgen

import (
	"bytes"
	"strings"
	"testing"
)

func TestOwnedClassUsesReceiver(t *testing.T) {
	s := shape{kind: shapeClassRef, structName: "MLXArray"}
	res := &Result{
		Receivers: []ReceiverBinding{
			{GoName: "MLXArray", IsClass: true},
		},
	}
	if !ownedClassUsesReceiver(res, s) {
		t.Errorf("ownedClassUsesReceiver(res, %v) = false, want true", s)
	}

	resNotClass := &Result{
		Receivers: []ReceiverBinding{
			{GoName: "MLXArray", IsClass: false},
		},
	}
	if ownedClassUsesReceiver(resNotClass, s) {
		t.Errorf("ownedClassUsesReceiver(resNotClass, %v) = true, want false (receiver is not class)", s)
	}

	resDiffName := &Result{
		Receivers: []ReceiverBinding{
			{GoName: "Other", IsClass: true},
		},
	}
	if ownedClassUsesReceiver(resDiffName, s) {
		t.Errorf("ownedClassUsesReceiver(resDiffName, %v) = true, want false (different name)", s)
	}
}

func TestClassReceiverDeduplication(t *testing.T) {
	// A generator where a class shape is returned by a bound function AND
	// declared as a receiver must emit the wrapper struct, check, and Close
	// exactly once, along with the class inspection methods.
	g := &Generator{Module: "TestMod"}
	res := &Result{
		Bound: []Binding{
			{
				ResultShape: shape{
					kind:       shapeClassRef,
					structName: "Worker",
					goType:     "*Worker",
					swift:      "TestMod.Worker",
				},
			},
		},
		Receivers: []ReceiverBinding{
			{
				GoName:   "Worker",
				TypeName: "Worker",
				IsClass:  true,
			},
		},
	}

	var b bytes.Buffer
	g.emitOwnedClasses(&b, "testmod", res)
	for _, r := range res.Receivers {
		g.emitReceiver(&b, "testmod", r)
	}
	out := b.String()

	if n := strings.Count(out, "type Worker struct"); n != 1 {
		t.Errorf("expected 1 'type Worker struct', got %d\nOutput:\n%s", n, out)
	}
	if n := strings.Count(out, "func (v *Worker) check("); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) check(', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) Close()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) Close()', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) TypeName()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) TypeName()', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) Pointer()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) Pointer()', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) RetainCount()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) RetainCount()', got %d", n)
	}
}

func TestClassResultOnlyControl(t *testing.T) {
	// A generator where a class shape is returned by a bound function with NO
	// receiver must emit the wrapper struct, check, Close, and inspection methods once.
	g := &Generator{Module: "TestMod"}
	res := &Result{
		Bound: []Binding{
			{
				ResultShape: shape{
					kind:       shapeClassRef,
					structName: "Worker",
					goType:     "*Worker",
					swift:      "TestMod.Worker",
				},
			},
		},
	}

	var b bytes.Buffer
	g.emitOwnedClasses(&b, "testmod", res)
	for _, r := range res.Receivers {
		g.emitReceiver(&b, "testmod", r)
	}
	out := b.String()

	if n := strings.Count(out, "type Worker struct"); n != 1 {
		t.Errorf("expected 1 'type Worker struct', got %d\nOutput:\n%s", n, out)
	}
	if n := strings.Count(out, "func (v *Worker) check("); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) check(', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) Close()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) Close()', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) TypeName()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) TypeName()', got %d", n)
	}
}

func TestClassReceiverOnlyControl(t *testing.T) {
	// A generator where a class is declared as a receiver with NO returning
	// bound function must emit the wrapper struct, check, Close, and inspection methods once.
	g := &Generator{Module: "TestMod"}
	res := &Result{
		Receivers: []ReceiverBinding{
			{
				GoName:   "Worker",
				TypeName: "Worker",
				IsClass:  true,
			},
		},
	}

	var b bytes.Buffer
	g.emitOwnedClasses(&b, "testmod", res)
	for _, r := range res.Receivers {
		g.emitReceiver(&b, "testmod", r)
	}
	out := b.String()

	if n := strings.Count(out, "type Worker struct"); n != 1 {
		t.Errorf("expected 1 'type Worker struct', got %d\nOutput:\n%s", n, out)
	}
	if n := strings.Count(out, "func (v *Worker) check("); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) check(', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) Close()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) Close()', got %d", n)
	}
	if n := strings.Count(out, "func (v *Worker) TypeName()"); n != 1 {
		t.Errorf("expected 1 'func (v *Worker) TypeName()', got %d", n)
	}
}

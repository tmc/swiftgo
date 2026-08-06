package swiftcall

import "testing"

func TestShapeNeedsStub(t *testing.T) {
	tests := []struct {
		name  string
		shape Shape
		want  bool
	}{
		{"free function", Shape{}, false},
		{"self pointer", Shape{Self: SelfPointer}, true},
		{"self metatype", Shape{Self: SelfMetatype}, true},
		{"indirect return", Shape{IndirectReturn: true}, true},
		{"throws", Shape{Throws: true}, true},
		{"self + throws", Shape{Self: SelfPointer, Throws: true}, true},
		{"all", Shape{Self: SelfPointer, IndirectReturn: true, Throws: true}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.shape.NeedsStub(); got != test.want {
				t.Fatalf("NeedsStub() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestShapeKey(t *testing.T) {
	// Every distinct shape must produce a distinct key.
	seen := make(map[uint8]Shape)
	for _, s := range []Shape{
		{},
		{Self: SelfPointer},
		{Self: SelfMetatype},
		{IndirectReturn: true},
		{Throws: true},
		{Self: SelfPointer, IndirectReturn: true},
		{Self: SelfPointer, Throws: true},
		{Self: SelfMetatype, IndirectReturn: true},
		{Self: SelfMetatype, Throws: true},
		{IndirectReturn: true, Throws: true},
		{Self: SelfPointer, IndirectReturn: true, Throws: true},
		{Self: SelfMetatype, IndirectReturn: true, Throws: true},
	} {
		k := s.key()
		if prev, ok := seen[k]; ok {
			t.Fatalf("shapes %+v and %+v produce the same key %d", prev, s, k)
		}
		seen[k] = s
	}
}

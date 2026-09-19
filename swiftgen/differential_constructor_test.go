package swiftgen

import "testing"

// urlShapedReceiver is a two-initializer receiver shaped like Foundation.URL:
// a file-path constructor whose Go name sorts first, and a string constructor
// that sorts after it. Every assertion below is about which of the two the
// differential builds the receiver with.
func urlShapedReceiver() ReceiverBinding {
	inits := []InitializerBinding{
		{GoName: "NewURLWithFileURLWithPath", Symbol: "$sFile", Params: []string{"string"}, Labels: []string{"fileURLWithPath"}},
		{GoName: "NewURLWithString", Symbol: "$sString", Params: []string{"string"}, Labels: []string{"string"}, Failable: true},
	}
	return ReceiverBinding{
		TypeName:     "URL",
		GoName:       "URL",
		Initializer:  inits[0].Symbol,
		InitParams:   inits[0].Params,
		InitLabels:   inits[0].Labels,
		Initializers: inits,
	}
}

// TestDifferentialConstructorIsNamed requires the constructor the differential
// builds a receiver with to follow withInitializer rather than the first
// element of the sorted initializer list.
//
// The first element is chosen by alphabetical order on the Go name, which is
// not a statement about the type: URL's file-path constructor sorts ahead of
// its string constructor because F precedes S. A differential that reads the
// list head everywhere compares every URL against a file URL, and the members
// that only a string URL can move -- scheme, host, port, query, fragment,
// user, password -- are then compared against a constant.
func TestDifferentialConstructorIsNamed(t *testing.T) {
	r := urlShapedReceiver()
	inits := r.initializers()

	t.Run("default is the first initializer", func(t *testing.T) {
		if got, want := r.primaryConstructor(), "NewURLWithFileURLWithPath"; got != want {
			t.Fatalf("primaryConstructor() = %q, want %q", got, want)
		}
		if r.differentialInitializer().Failable {
			t.Fatal("the file-path constructor is not failable")
		}
		if got, want := r.verifyPrefix(), "swiftVerifyURL"; got != want {
			t.Fatalf("verifyPrefix() = %q, want %q", got, want)
		}
		if got, want := r.caseName("scheme"), "URL.scheme"; got != want {
			t.Fatalf("caseName() = %q, want %q", got, want)
		}
	})

	t.Run("an arm follows its own initializer", func(t *testing.T) {
		arm := r.withInitializer(inits[1], "String")
		if got, want := arm.primaryConstructor(), "NewURLWithString"; got != want {
			t.Fatalf("primaryConstructor() = %q, want %q", got, want)
		}
		if got, want := arm.Initializer, "$sString"; got != want {
			t.Fatalf("Initializer = %q, want %q", got, want)
		}
		if got, want := arm.InitLabels[0], "string"; got != want {
			t.Fatalf("InitLabels[0] = %q, want %q", got, want)
		}
		if !arm.differentialInitializer().Failable {
			t.Fatal("the string constructor is failable and the arm did not say so")
		}
	})

	t.Run("an arm spells its own Swift expression", func(t *testing.T) {
		g := &Generator{Module: "Foundation"}
		base := g.receiverSwiftExpr(r, g.receiverSwiftArgs(r, 0))
		arm := r.withInitializer(inits[1], "String")
		got := g.receiverSwiftExpr(arm, g.receiverSwiftArgs(arm, 0))
		if base == got {
			t.Fatalf("both constructors spell %q; the arm did not change the expression", got)
		}
		if want := "URL(fileURLWithPath: "; len(base) < len(want) || base[:len(want)] != want {
			t.Fatalf("default expression = %q, want a %s call", base, want)
		}
		if want := "URL(string: "; len(got) < len(want) || got[:len(want)] != want {
			t.Fatalf("arm expression = %q, want a %s call", got, want)
		}
	})

	t.Run("an arm does not collide with the default", func(t *testing.T) {
		arm := r.withInitializer(inits[1], "String")
		if arm.verifyPrefix() == r.verifyPrefix() {
			t.Fatalf("both arms name their helpers %q, so the generated package would declare one twice", arm.verifyPrefix())
		}
		if arm.caseName("scheme") == r.caseName("scheme") {
			t.Fatalf("both arms call their case %q, so a reader cannot tell which URL each row measured", arm.caseName("scheme"))
		}
	})

	t.Run("the view does not disturb the binding it came from", func(t *testing.T) {
		_ = r.withInitializer(inits[1], "String")
		if got, want := r.primaryConstructor(), "NewURLWithFileURLWithPath"; got != want {
			t.Fatalf("after taking an arm, primaryConstructor() = %q, want %q", got, want)
		}
		if got, want := len(r.initializers()), 2; got != want {
			t.Fatalf("after taking an arm, initializers() = %d, want %d", got, want)
		}
	})
}

// TestDifferentialArmsCoverEveryInitializer requires differentialArms to
// answer one view per constructor, and a single-constructor receiver to keep
// exactly the one view it had.
func TestDifferentialArmsCoverEveryInitializer(t *testing.T) {
	arms := differentialArms(urlShapedReceiver())
	if got, want := len(arms), 2; got != want {
		t.Fatalf("differentialArms = %d views, want %d", got, want)
	}
	if got, want := arms[0].primaryConstructor(), "NewURLWithFileURLWithPath"; got != want {
		t.Fatalf("arms[0] builds with %q, want %q", got, want)
	}
	if got, want := arms[1].primaryConstructor(), "NewURLWithString"; got != want {
		t.Fatalf("arms[1] builds with %q, want %q", got, want)
	}
	if arms[0].verifyPrefix() == arms[1].verifyPrefix() {
		t.Fatalf("two views name their helpers %q", arms[0].verifyPrefix())
	}

	one := urlShapedReceiver()
	one.Initializers = one.Initializers[:1]
	if got, want := len(differentialArms(one)), 1; got != want {
		t.Fatalf("a one-constructor receiver took %d views, want %d", got, want)
	}
}

// TestFloatTestFollowsEveryInitializer requires the predicate that decides the
// math import to read every constructor.
//
// It read InitParams alone, which is the primary's. The differential now
// builds a receiver per constructor, and Date's first is Foundation's
// no-argument init while init(timeIntervalSince1970:) takes a Double: the
// float sample schedule spells math.Copysign, so the generated test used math
// in a file that did not import it and would not compile.
func TestFloatTestFollowsEveryInitializer(t *testing.T) {
	inits := []InitializerBinding{
		{GoName: "NewDate", Symbol: "$sNow"},
		{GoName: "NewDateWithTimeIntervalSince1970", Symbol: "$sEpoch", Params: []string{"float64"}, Labels: []string{"timeIntervalSince1970"}},
	}
	r := ReceiverBinding{
		TypeName:     "Date",
		GoName:       "Date",
		Initializer:  inits[0].Symbol,
		InitParams:   inits[0].Params,
		Initializers: inits,
	}
	if containsFloat(r.InitParams) {
		t.Fatal("the primary takes no float, so this receiver cannot witness the widening")
	}
	if !packageUsesFloatTest(nil, []ReceiverBinding{r}) {
		t.Fatal("a float in a non-primary constructor did not ask for the math import")
	}
}

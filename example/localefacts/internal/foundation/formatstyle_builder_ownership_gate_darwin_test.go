//go:build darwin

package foundation

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// formatStyleBuilderURL carries every component a builder can show or hide,
// userinfo included, so each builder's option moves the answer.
const (
	formatStyleBuilderURL  = "https://jane:s3cr3t@www.example.com:8443/a/b?q=1#frag"
	formatStyleBuilderBase = "https://example.com:8443/a/b?q=1#frag"
)

// formatStyleOption is what the two display option types share.
type formatStyleOption interface {
	Close() error
	Description() (string, error)
}

// A formatStyleBuilderArm is one builder under weight: fresh makes the option
// it is applied with and answers the builder applied to that option, and want
// is base.builder(option).format(formatStyleBuilderURL), measured in Swift.
// Every want differs from formatStyleBuilderBase, so a builder that ignored its
// option or answered its receiver fails the arm.
type formatStyleBuilderArm struct {
	name  string
	want  string
	fresh func(t *testing.T) (formatStyleOption, func(*URLFormatStyle) (*URLFormatStyle, error))
}

func builderArm[O formatStyleOption](name, want string, option func(t *testing.T) O, apply func(*URLFormatStyle, O) (*URLFormatStyle, error)) formatStyleBuilderArm {
	return formatStyleBuilderArm{name: name, want: want, fresh: func(t *testing.T) (formatStyleOption, func(*URLFormatStyle) (*URLFormatStyle, error)) {
		o := option(t)
		return o, func(s *URLFormatStyle) (*URLFormatStyle, error) { return apply(s, o) }
	}}
}

func componentOption(factory func() (*URLFormatStyleComponentDisplayOption, error)) func(t *testing.T) *URLFormatStyleComponentDisplayOption {
	return func(t *testing.T) *URLFormatStyleComponentDisplayOption {
		t.Helper()
		o, err := factory()
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
}

// formatStyleBuilderKeepHost omits a subdomain the URL does not have, so the
// host builder's answer shows "www" where the receiver's hides it, and its
// option holds heap storage as the receiver's does.
func formatStyleBuilderKeepHost(t *testing.T) *URLFormatStyleHostDisplayOption {
	t.Helper()
	h, err := lib.URLFormatStyleHostDisplayOptionOmitSpecificSubdomains([]string{"mail", "a subdomain long enough to live on the heap"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestURLFormatStyleBuilderOwnership checks the convention all eight
// URL.FormatStyle builders bind, measured in SIL as
// (@in_guaranteed Option, @in_guaranteed URL.FormatStyle) -> @out URL.FormatStyle:
// the builder borrows its option and its receiver, and answers a new style the
// caller owns and must Close. Each builder is weighed on its own; the eight
// bodies are emitted by one path, and one path is exactly what a later special
// case would stop them sharing.
//
// The receiver's host option holds a Set of heap strings made fresh for every
// cycle, and so, for host(_:), does the builder's own option. Every answer
// therefore retains an allocation the cycle made, whatever component its
// builder changed: a retain the binding fails to balance, on the receiver, the
// option or the answer, keeps that allocation alive, and the footprint sees
// it. A receiver built once would not do: a retain on storage that outlives
// the loop allocates nothing.
//
// A borrowed value the binding wrongly destroyed is a release too many on
// storage reused for every cycle, so the option's description and the
// receiver's own format, read after 2000 builds on the same pair, are the
// witnesses. The "unreleased" subtest requires that an answer never released
// is red, so a green balance is a measurement that could have failed.
func TestURLFormatStyleBuilderOwnership(t *testing.T) {
	always, err := lib.URLFormatStyleComponentDisplayOptionAlways()
	if err != nil {
		t.Fatal(err)
	}
	defer always.Close()
	never, err := lib.URLFormatStyleComponentDisplayOptionNever()
	if err != nil {
		t.Fatal(err)
	}
	defer never.Close()
	u, err := lib.NewURLWithString(formatStyleBuilderURL)
	if err != nil || u == nil {
		t.Fatalf("URL(string:) = %v, %v", u, err)
	}
	defer u.Close()

	arms := []formatStyleBuilderArm{
		builderArm("scheme", "example.com:8443/a/b?q=1#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionNever), (*URLFormatStyle).Scheme),
		builderArm("user", "https://jane@example.com:8443/a/b?q=1#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionAlways), (*URLFormatStyle).User),
		builderArm("password", "https://:s3cr3t@example.com:8443/a/b?q=1#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionAlways), (*URLFormatStyle).Password),
		builderArm("host", "https://www.example.com:8443/a/b?q=1#frag",
			formatStyleBuilderKeepHost, (*URLFormatStyle).Host),
		builderArm("port", "https://example.com/a/b?q=1#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionNever), (*URLFormatStyle).Port),
		builderArm("path", "https://example.com:8443?q=1#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionNever), (*URLFormatStyle).Path),
		builderArm("query", "https://example.com:8443/a/b#frag",
			componentOption(lib.URLFormatStyleComponentDisplayOptionNever), (*URLFormatStyle).Query),
		builderArm("fragment", "https://example.com:8443/a/b?q=1",
			componentOption(lib.URLFormatStyleComponentDisplayOptionNever), (*URLFormatStyle).Fragment),
	}

	// newBase answers the receiver every builder is applied to: user and
	// password hidden, "www" omitted, every other component shown.
	newBase := func(t *testing.T, host *URLFormatStyleHostDisplayOption) *URLFormatStyle {
		t.Helper()
		base, err := lib.NewURLFormatStyle(always, never, never, host, always, always, always, always)
		if err != nil {
			t.Fatal(err)
		}
		return base
	}

	// apply answers build(base).format(u) and releases the new style unless
	// leak is set, in which case it frees only the Go storage and leaves the
	// Swift value, and whatever it retains, alive.
	apply := func(t *testing.T, arm formatStyleBuilderArm, base *URLFormatStyle, build func(*URLFormatStyle) (*URLFormatStyle, error), leak bool) {
		t.Helper()
		style, err := build(base)
		if err != nil {
			t.Fatal(err)
		}
		got, err := style.Format(u)
		if leak {
			style.value.Discard()
		} else if cerr := style.Close(); cerr != nil {
			t.Fatal(cerr)
		}
		if err != nil {
			t.Fatal(err)
		}
		if got != arm.want {
			t.Fatalf("%s(_:).format(_:) = %q, want %q", arm.name, got, arm.want)
		}
	}

	for _, arm := range arms {
		// cycle builds one answer from a fresh receiver and option. With
		// unreleased set the answer is never released; with control set
		// everything the builder touched is released and an unrelated heap
		// option is leaked instead. The control must be unrelated: a leaked
		// copy of anything the answer shares keeps the same allocation alive
		// as a leak in the binding would, so a binding that leaked could not
		// be told from its own calibration, and Balance would report the
		// instrument rather than the builder.
		cycle := func(t *testing.T, unreleased, control bool) {
			host := formatStyleOwnershipHost(t)
			base := newBase(t, host)
			opt, build := arm.fresh(t)
			apply(t, arm, base, build, unreleased)
			for _, c := range []interface{ Close() error }{opt, base, host} {
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if control {
				formatStyleOwnershipHost(t).value.Discard()
			}
		}

		t.Run(arm.name, func(t *testing.T) {
			t.Run("reused", func(t *testing.T) {
				host := formatStyleOwnershipHost(t)
				defer host.Close()
				base := newBase(t, host)
				defer base.Close()
				opt, build := arm.fresh(t)
				defer opt.Close()
				before, err := opt.Description()
				if err != nil {
					t.Fatal(err)
				}
				for range 2000 {
					apply(t, arm, base, build, false)
				}
				after, err := opt.Description()
				if err != nil {
					t.Fatal(err)
				}
				if after != before {
					t.Fatalf("option after 2000 builds: description = %q, want %q", after, before)
				}
				if got, err := base.Format(u); err != nil || got != formatStyleBuilderBase {
					t.Fatalf("receiver after 2000 builds: Format = %q, %v, want %q", got, err, formatStyleBuilderBase)
				}
			})

			t.Run("balance", func(t *testing.T) {
				swiftgen.Balance(t, 8000, func(n int) {
					for range n {
						cycle(t, false, false)
					}
				}, func(n int) {
					for range n {
						cycle(t, false, true)
					}
				})
			})

			// unreleased is the tooth for the answer's ownership, stated
			// as a red: the same footprint judgment that passes the
			// balanced loop must fail a loop that never releases the style
			// the builder answered.
			t.Run("unreleased", func(t *testing.T) {
				var r recordingReporter
				r.T = t
				floor, per := swiftgen.Footprint(&r, 8000, func(n int) {
					for range n {
						cycle(t, true, false)
					}
				})
				if r.errors == 0 {
					t.Fatalf("not releasing the answer of %s(_:) passed the footprint: floor=%d per-window=%v", arm.name, floor, per)
				}
				t.Logf("not releasing the answer of %s(_:) is red: floor=%d per-window=%v", arm.name, floor, per)
			})
		})
	}
}

// recordingReporter counts Errorf calls instead of failing the test, so a
// gate can require that a footprint judgment fails.
type recordingReporter struct {
	*testing.T
	errors int
}

func (r *recordingReporter) Errorf(format string, args ...any) {
	r.errors++
	r.T.Logf("recorded: "+format, args...)
}

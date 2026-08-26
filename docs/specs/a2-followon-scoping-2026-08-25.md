# A2b/A2c/A2d — scoped follow-on units from the A2 record (2026-08-25)

Author: path-a (7A91760B). Derived from docs/specs/a2-actors-and-main-actor-2026-08-25.md §9 and the analyzer's acceptance of the three-way split. Preregistered for the next run, NOT started here.

## A2b — swiftui ↔ swiftmainloop pump integration

**What**: wire swiftmainloop's CFRunLoop into swiftui's TestMain so both the
Go channel loop and the dispatch main queue are drained by one run loop on
the main thread. Today they are separate: swiftui's TestMain selects over
`swiftuiMain` (a Go func channel) and never touches the dispatch main queue,
while swiftmainloop's `Loop.Run` drains it. A swiftui process making a
@MainActor call today hangs forever with no diagnostic.

**Named prerequisite**: the S5 dated addendum
(s5-gate-dated-addendum-2026-08-25.md) records this as a live correctness
hazard. The falsifier is documented there: a test making a @MainActor call
from a non-main goroutine that completes within a bounded window proves the
pump is wired.

**Design question**: does swiftui's `onMain` migrate to swiftmainloop's
`Loop.Do`, or does swiftmainloop absorb the Go channel? The former is less
disruptive; the latter removes a redundant mechanism. Decide at implementation
preregistration.

## A2c — actor instance method generation

**What**: generate the Tj/TjTu dispatch thunk pair for actor instance methods
so they are callable through generated bindings rather than only through
swiftmainloop's hand-written gates.

**Current state**: the thunk pair is measured (A2 record §2), the calling
convention is understood (thunk allocates the callee's frame itself; caller
passes receiver in x20 and argument in x0, then branches), and the gates prove
correctness. What is missing is the GENERATOR emitting these plans for actor
declarations.

**Design question**: the current refusal in asyncCommonRefusal is keyed on
ScopeActor. Per the analyzer's design note, refusing BY NAME over-refuses
when the name changes. The honest fix may be to refuse by property instead:
refuse when the declaration is an actor-body member whose Tj/TjTu pair has
not been measured, rather than because its scope says "actor". This interacts
with A2b (once the pump is wired, actor calls become reachable from swiftui
and the generation gap becomes user-visible).

## A2d — refused-by-name → refused-by-property across async.go

**What**: audit every name-based refusal in async.go and replace those that
over-refuse with property-based predicates. The ScopeActor branch was removed
as unreachable (73ac52a); what remains is the top-level-function refusal at
async.go:227 which catches actor members incidentally. Each refusal should
name the PROPERTY that makes the declaration unbindable, not the category
label it happens to fall under.

**Prerequisite**: A2b and A2c must land first, since removing a name-based
refusal without measuring the replacement path would widen admission beyond
what is tested.

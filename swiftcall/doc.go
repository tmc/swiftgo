// Package swiftcall provides a low-level calling convention translation
// between Go and Swift on darwin/arm64.
//
// The package uses an assembly trampoline (swiftcall_darwin_arm64.s)
// executing on the g0 stack via runtime.cgocall to safely transition
// between Go and Swift.
//
// The assembly trampoline handles assigning the self pointer to the x20
// register and zeroing the x21 register (used by Swift for error returns).
//
// # What the trampoline drives
//
// The trampoline loads x0 through x7, v0 through v7 and up to eight stack
// slots, puts self in x20, the indirect result address in x8, and zeroes x21.
// On return it reads x0, x1, x2, v0 through v3, and x21.
//
// [Invoke] is the entry point that reaches all of it. Each argument carries a
// [Kind] saying which register file it belongs to, because the two files are
// consumed independently and each densely in argument order: the third
// argument of a function is not in general in the third register of anything.
// A [KindVector] argument is 128 bits wide and occupies a whole vector
// register, which is why an argument is a pair of words rather than one.
//
// [Call] and [CallIndirect] remain the word-only entry points. They take a
// fixed seven-word block and reach x0 through x6, which is all their callers
// need.
//
// # What it does not do
//
// A stack slot is eight bytes. Darwin packs a stacked argument to its own
// width rather than to a word, so a Float or an Int32 in a stack slot is
// misplaced; only word-sized types may spill. Invoke cannot detect this and
// does not try, so a caller stacking a narrower type gets a wrong answer.
// A vector argument that would spill is refused outright, since a 16-byte
// slot at 16-byte alignment is not something the word-oriented spill area can
// express.
//
// It does not touch x22, the async task context. An async Swift function
// called through this path runs with no task context: measured, the callee
// reads its continuation out of x22 and branches through whatever the register
// held, and the process dies with EXC_BAD_ACCESS. Not every async callee
// faults there -- a call-free body compiled with wrapping arithmetic is
// lowered to a funclet that touches no runtime at all -- so "calling an async
// entry through this path always crashes" is not a rule to write a test
// against; what is a rule is that the call is wrong.
//
// That shape is refused before it reaches here:
// [github.com/tmc/swiftgo/swiftinterface.Classify] gives an async or
// actor-isolated declaration the verdict VerdictAsync or
// VerdictActorIsolated. Only VerdictDirect and VerdictStub are bound. A
// caller reaching Call or Invoke directly, without that classification, gets
// no such refusal.
//
// # Async calls
//
// [AsyncPlan] is the async convention, which is not this one with a suspension
// added. The caller creates a task, allocates the callee's frame from the task
// allocator at a size read from the callee's own async function pointer --
// [ReadAsyncFunction] -- writes a two-word {Parent, ResumeParent} header,
// passes the arguments in x0 through x7 and the context in x22, and supplies
// its own continuation, because every resume funclet the compiler emits is a
// local symbol that dlsym cannot find. A throwing async callee returns its
// error in x20, not the x21 a synchronous throwing callee uses, and the result
// of a suspending call arrives on a thread the caller did not create.
//
// [AsyncPlan.Start], [AsyncCall.Enqueue] and [AsyncCall.Wait] are those three
// steps. The global executor is not hooked and no thread is donated to it. See
// docs/specs/a1-async-completion-2026-08-17.md.
//
// Two placements are not ordinary arguments and [AsyncPlan.StartWith] takes
// them separately. An INDIRECT RESULT travels in x0 as a LEADING argument, so
// every declared argument shifts up one register -- not the x8 of the
// synchronous path -- and the buffer is the caller's, of at least the result
// type's value witness Size, alive until the completion arrives. A RECEIVER
// travels in x20 at ENTRY, which is the same register the error comes back in
// on RESUME; they are different phases of one call. Nobody on the async path
// retains the receiver, so the caller's own reference must span the completion
// rather than the enqueue. See docs/specs/f2-coreai-async-route-2026-08-17.md.
//
// # Argument lifetimes are the caller's responsibility
//
// Arguments arrive as uintptr, which the garbage collector does not treat as
// a pointer. Call pins the argument block itself, but pinning a block of
// uintptr says nothing about the memory those words address: the collector
// cannot see through a uintptr to its referent. It follows that swiftcall
// cannot keep any argument alive, cannot keep any argument at a fixed
// address, and offers no guarantee about Go memory reached through an
// argument.
//
// A caller passing the address of Go memory must therefore, for the duration
// of the call, keep the object reachable with [runtime.KeepAlive] placed
// after the call returns, and hold its address fixed with a [runtime.Pinner].
// Pinning is what actually matters, and [runtime.KeepAlive] alone is not
// enough: Go memory that has not escaped may live on the goroutine stack, and
// a stack can be moved. Pinning also forces the object onto the heap, which
// is what makes its address stable. This applies equally to memory Swift only
// reads and to memory Swift writes into.
//
// Pointers into memory Swift owns need none of this.
package swiftcall

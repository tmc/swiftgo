package swiftgen

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// receiverInitWords checks the direct result that emitReceiver can store.
// It consumes an already qualified plan; neither parameter arity nor runtime
// layout establishes a calling convention. The emitted layout check protects
// the store after the plan has established the word count.
func receiverInitWords(isClass bool, plan swiftcall.Plan) (int, error) {
	if isClass || plan.IndirectResult {
		return 0, nil
	}
	r := plan.Result
	if r.Kind == swiftcall.ResultNone {
		return 0, nil
	}
	if r.Kind != swiftcall.ResultInt || r.Reg != 0 || r.Count < 0 || r.Count > initResultRegisterLimit {
		return 0, fmt.Errorf("unsupported direct receiver result: %+v", r)
	}
	if r.Count == 0 {
		return 1, nil
	}
	return r.Count, nil
}

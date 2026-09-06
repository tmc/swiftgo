#!/usr/bin/env python3
"""pintax_selftest.py -- check the pin classifier against hand-audited commits.

This tests the INSTRUMENT, not the project. It asserts nothing about the rate;
it asserts that specific commits, each read by hand, land in the class they
belong to. It also asserts the fixture list is non-empty and that every fixture
commit was actually found in the history walked -- a self-test that silently
matches nothing is the failure mode this file exists to avoid.
"""
import sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pintax

# hash -> (expected flags, why -- read by hand from `git show`)
FIX = {
    # ledger refreeze, one testdata file, no code
    "809278173473e80aa48d1a07ebde2eb3913def51":
        (dict(D1=True,  D3=True,  D3c=True,  D5=True),
         "swiftgen/testdata/swiftfixture.ledger.json only"),
    # one pinned count in a testdata json
    "ee91d50dcc5a232bdc6d43d23f1b6cea21b1590b":
        (dict(D1=True,  D3=True,  D3c=True,  D5=True),
         "swiftgen/testdata/f1/f1-closure-admission.json only"),
    # testdata + a *_test.go whose changed lines only move literals
    "d4fd87e548f9894c3abe0f9161d39d8b12ad50b4":
        (dict(D1=False, D3=True,  D3c=True,  D5=True),
         "ledger + initializer_kind_sole_darwin_test.go, literal-only"),
    # message says "repin", but the test diff deletes a switch case and a map
    # entry: the expectation SET changed shape, not just its numbers.
    "ac5c58e0ec8d25ab3d7bccfe93cf5a351780cde2":
        (dict(D1=False, D3=False, D3c=False, D4=True, D5=True),
         "repin subject, but swiftui_first_blocker_darwin_test.go loses a case"),
    # pure logic
    "23793f82c81d0f9be429ccd49621a8a2c448af36":
        (dict(D1=False, D3=False, D3c=False, D5=False),
         "swiftcall/capturestub: new .go/.s/doc/test, no pinned data"),
}

def main():
    commits = {c["h"]: c for c in pintax.collect()}
    assert FIX, "fixture table is empty"
    missing = [h for h in FIX if h not in commits]
    if missing:
        print("FAIL: fixture commits not present in the walked history: %s" % missing)
        return 1
    checked = bad = 0
    for h, (want, why) in FIX.items():
        got = commits[h]
        for k, v in want.items():
            checked += 1
            if bool(got[k]) != v:
                bad += 1
                print("FAIL %s %s: want %s got %s  (%s)" % (h[:12], k, v, bool(got[k]), why))
    if checked == 0:
        print("FAIL: no assertions ran")
        return 1
    print("checked %d classifications across %d hand-audited commits: %d bad"
          % (checked, len(FIX), bad))
    return 1 if bad else 0

if __name__ == "__main__":
    sys.exit(main())

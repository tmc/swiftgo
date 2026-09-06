#!/usr/bin/env python3
"""pintax.py -- measure the rate of "pin-only" commits in swiftgo history.

A PIN commit is one whose diff moves only pinned expectation data and no
program logic. Classification is on what the diff CHANGED, never on what the
message said; the message grep is reported only as a cross-check proxy.

Pinned data has two homes in this repo, and they are kept separate because the
answer is sensitive to whether you count the second:

  CODEPIN  generated tables and frozen fixtures the code is checked against:
           *.gen.go, */testdata/*, *.ledger.json, *.golden, *.txtar,
           internal/{cryptokit,coreaidelegates}/*.json
  DOCPIN   recorded measurements under docs/specs/*.json

  TESTPIN  a changed line inside a *_test.go whose structure is unchanged --
           the line is identical once every number literal is replaced by '#'
           and every string literal by '$'. Comment-only lines are ignored.
           This is what "repin the gate from 463 to 473" looks like, and a
           file-level classifier cannot see it.

  LOGIC    everything else: non-test .go, build files, scripts.

Definitions reported:
  D1 codepin-only     only CODEPIN files changed
  D2 +docs/prose      CODEPIN plus DOCPIN/markdown, no test, no logic
  D3 +test literals   D2 plus *_test.go whose changed lines are all TESTPIN
  D3c code-only D3    like D3 but DOCPIN counted as DOC, and a commit that
                      changes ONLY docs is not a pin commit
  D4 message grep     PROXY. subject matches pin/repin/refreeze/...
  D5 pin-touch        UPPER BOUND over the globs above -- any commit touching
                      CODEPIN or DOCPIN at all. It is NOT an upper bound on
                      pinned data in general: pin maintenance hand-stored in a
                      non-test .go file is LOGIC to every arm, D5 included.
                      internal/gateledger/gateledger.go carries recorded
                      verification stamps that no arm here counts.

This is a MEASUREMENT, not a gate. It never fails on a threshold.
"""
import re, subprocess, sys, os, collections


REV = os.environ.get("PINTAX_REV", "HEAD")   # measure a branch other than HEAD

def git(*a):
    return subprocess.run(["git"] + list(a), capture_output=True, text=True).stdout

CODEPIN = re.compile(r"\.gen\.go$|(^|/)testdata/|\.(golden|txtar)$|\.ledger\.json$|^internal/(cryptokit|coreaidelegates)/.*\.json$")
DOCPIN  = re.compile(r"^docs/specs/.*\.json$")
DOC     = re.compile(r"^docs/|^plans/|\.md$|\.txt$|^README")
TEST    = re.compile(r"_test\.go$")

def cls(f):
    # A hand-written *_test.go is a test even when it sits under testdata/.
    # Classifying it as CODEPIN would route it around literal_only, counting
    # a real logic edit as pinned data. Order matters here.
    if TEST.search(f):    return "TEST"
    if CODEPIN.search(f): return "CODEPIN"
    if DOCPIN.search(f):  return "DOCPIN"
    if DOC.search(f):     return "DOC"
    return "LOGIC"

NUM = re.compile(r"-?\b\d[\d_]*(\.\d+)?\b")
STR = re.compile(r'"(\\.|[^"\\])*"')
def skeleton(line):
    s = STR.sub("$", line)
    s = re.sub(r"//.*$", "", s)          # trailing comment
    s = NUM.sub("#", s)
    return " ".join(s.split())

def literal_only(h, files):
    """True if every changed line in these test files leaves the skeleton set unchanged."""
    for f in files:
        out = git("show", "-U0", "--format=", "--no-renames", h, "--", f)
        add, rem = [], []
        for ln in out.splitlines():
            if ln.startswith("+++") or ln.startswith("---"): continue
            if not ln or ln[0] not in "+-": continue
            body = ln[1:]
            if body.strip().startswith("//"): continue   # comment-only line
            sk = skeleton(body)
            if not sk: continue
            (add if ln[0] == "+" else rem).append(sk)
        if collections.Counter(add) != collections.Counter(rem):
            return False
    return True

MSG = re.compile(r"repin|re-pin|refreeze|re-freeze|rebaseline|re-baseline|pinned|\bpin\b|regenerate|refresh.*(golden|ledger|expect|count)|update.*(golden|ledger|expectation|census|count)", re.I)

def collect(repo=None):
    """Classify every non-merge commit in repo. Returns a list of dicts."""
    os.chdir(repo or os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    # ---- collect commits ---------------------------------------------------------
    raw = git("log", REV, "--no-merges", "--format=C\t%H\t%s", "--numstat", "--no-renames")
    commits = []
    cur = None
    for ln in raw.splitlines():
        p = ln.split("\t")
        if p[0] == "C" and len(p) >= 3:
            cur = {"h": p[1], "subj": p[2], "files": [], "churn": 0}
            commits.append(cur)
        elif len(p) >= 3 and cur is not None:
            a = 0 if p[0] == "-" else int(p[0]); d = 0 if p[1] == "-" else int(p[1])
            cur["files"].append(p[2]); cur["churn"] += a + d
    commits = [c for c in commits if c["files"]]

    for c in commits:
        k = set(cls(f) for f in c["files"])
        c["k"] = k
        c["nf"] = len(c["files"])
        tf = [f for f in c["files"] if cls(f) == "TEST"]
        c["lit"] = literal_only(c["h"], tf) if (tf and "LOGIC" not in k) else False
        cp, dp = "CODEPIN" in k, "DOCPIN" in k
        t, lo, dc = "TEST" in k, "LOGIC" in k, "DOC" in k
        c["D1"] = cp and k == {"CODEPIN"}
        c["D2"] = (cp or dp) and not t and not lo
        c["D3"] = (cp or dp) and not lo and (not t or c["lit"])
        c["D3c"] = cp and not lo and (not t or c["lit"])
        c["D4"] = bool(MSG.search(c["subj"]))
        c["D5"] = cp or dp
    return commits

if __name__ == "__main__":
    commits = collect(sys.argv[1] if len(sys.argv) > 1 else None)
    tot = len(commits)
    print("tree: %s" % os.getcwd())
    print("HEAD: %s" % git("rev-parse", REV).strip())
    first = git("rev-list", REV).split()[-1]
    print("range: %s .. %s" % (git("log","-1","--format=%cs",first).strip(), git("log","-1","--format=%cs",REV).strip()))
    print("non-merge commits with a diff: %d\n" % tot)

    keys = ["D1","D2","D3","D3c","D4","D5"]
    print("== rate by window (newest first) ==")
    print("%-10s %-6s %s" % ("window","n"," ".join("%-14s" % k for k in keys)))
    for w in (60,120,250,500,tot):
        sub = commits[:w]
        n = len(sub)
        cells = []
        for k in keys:
            c = sum(1 for x in sub if x[k])
            cells.append("%-14s" % ("%d (%4.1f%%)" % (c, 100.0*c/n)))
        print("%-10s %-6d %s" % ("all" if w==tot else "last %d"%w, n, " ".join(cells)))

    print("\n== non-overlapping buckets of 100 commits, newest first (accelerating?) ==")
    for i in range(0, tot, 100):
        sub = commits[i:i+100]; n = len(sub)
        print("commits %4d-%-4d n=%-4d %s" % (i+1, i+len(sub), n,
            " ".join("%s %2d (%4.1f%%)" % (k, sum(1 for x in sub if x[k]), 100.0*sum(1 for x in sub if x[k])/n) for k in ("D1","D3","D3c","D5"))))

    print("\n== rate by ISO week (time-normalized; is it accelerating?) ==")
    wk = {}
    for c in commits:
        w = git("log", "-1", "--format=%cd", "--date=format:%G-W%V", c["h"]).strip()
        wk.setdefault(w, []).append(c)
    for w in sorted(wk):
        sub = wk[w]; n = len(sub)
        print("%-9s n=%-4d %s" % (w, n, " ".join("%s %2d (%4.1f%%)" % (k, sum(1 for x in sub if x[k]), 100.0*sum(1 for x in sub if x[k])/n) for k in ("D1","D3","D3c","D5"))))

    print("\n== cost per pin commit ==")
    for k in ("D1","D2","D3","D3c"):
        sel = [c for c in commits if c[k]]
        if not sel:
            print("%s: n=0 -- NOT-FOUND, no cost to report" % k); continue
        print("%s: n=%d  mean files=%.1f (max %d)  mean churn=%.0f lines (median %d, max %d)" % (
            k, len(sel), sum(c["nf"] for c in sel)/len(sel), max(c["nf"] for c in sel),
            sum(c["churn"] for c in sel)/len(sel),
            sorted(c["churn"] for c in sel)[len(sel)//2], max(c["churn"] for c in sel)))

    print("\n== churn share: lines in pinned data vs all lines (whole history) ==")
    pin = allc = 0
    for ln in git("log",REV,"--no-merges","--format=","--numstat","--no-renames").splitlines():
        p = ln.split("\t")
        if len(p) < 3 or p[0] == "-": continue
        t = int(p[0]) + int(p[1]); allc += t
        if CODEPIN.search(p[2]) or DOCPIN.search(p[2]): pin += t
    print("pinned lines=%d  all lines=%d  share=%.1f%%" % (pin, allc, 100.0*pin/allc))

    print("\n== D3c pin commits, newest first (audit list) ==")
    for c in commits:
        if c["D3c"]:
            print("%s files=%-3d churn=%-5d %s" % (c["h"][:12], c["nf"], c["churn"], c["subj"]))

    print("\n== D4 message hits that are NOT D3 (proxy false positives) ==")
    n=0
    for c in commits:
        if c["D4"] and not c["D3"]:
            n+=1
            if n<=25: print("%s %s" % (c["h"][:12], c["subj"]))
    print("(total %d)" % n)
    print("\n== D3 pin commits whose subject does NOT match the grep (proxy false negatives) ==")
    n=0
    for c in commits:
        if c["D3"] and not c["D4"]:
            n+=1
            if n<=25: print("%s %s" % (c["h"][:12], c["subj"]))
    print("(total %d)" % n)

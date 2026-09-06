#!/bin/bash
# pintax.sh measures the rate of "pin-only" commits in swiftgo history.
#
# A pin commit is one whose diff moves only PINNED EXPECTATION DATA -- recorded
# counts, golden call plans, generated tables, frozen ledgers, testdata fixtures,
# and hardcoded literal expectations inside tests -- and no program logic.
# Classification is on what the diff CHANGED, not on what the message said; the
# message grep is reported only as a cross-check proxy.
#
# This is a MEASUREMENT, not a gate. It never fails on a threshold.
#
# Definitions reported (see README block at the bottom of the output):
#   D1 data-only   : every changed file is generated/pinned DATA (no .go logic, no tests)
#   D2 data+docs   : D1 plus prose/spec files may move
#   D3 data+literal: D2 plus *_test.go files whose changed LINES are literal-only
#                    (map entries, numeric/string constants) -- no statements
#   D4 msg-grep    : subject matches pin/repin/refreeze/rebaseline (PROXY)
#   D5 pin-touch   : any commit touching pinned data at all (UPPER BOUND; counts
#                    pin churn carried inside feature commits)
#
# Usage: scripts/pintax.sh [repo-dir]
set -u
cd "${1:-$(dirname "$0")/..}" || exit 1

TMP=$(mktemp -d) ; trap 'rm -rf "$TMP"' EXIT

echo "tree: $(pwd)"
echo "HEAD: $(git rev-parse HEAD)"
echo "range: $(git log -1 --format=%cs $(git rev-list HEAD | tail -1)) .. $(git log -1 --format=%cs HEAD)"
echo

# ---- pass 1: per-commit file classes and churn --------------------------------
git log --no-merges --format='C%x09%H%x09%s' --numstat --no-renames |
awk -F'\t' '
function cls(f) {
  if (f ~ /\.gen\.go$/)                       return "DATA"
  if (f ~ /(^|\/)testdata\//)                 return "DATA"
  if (f ~ /\.(golden|txtar|ledger\.json)$/)   return "DATA"
  if (f ~ /^docs\/specs\/.*\.json$/)          return "DATA"
  if (f ~ /^internal\/(cryptokit|coreaidelegates)\/.*\.json$/) return "DATA"
  if (f ~ /\.(md|txt)$/ || f ~ /^docs\// || f ~ /^plans\// || f ~ /^README/) return "DOC"
  if (f ~ /_test\.go$/)                       return "TEST"
  return "LOGIC"
}
function flush() {
  if (h=="") return
  printf "%s\t%s\t%s\t%d\t%d\t%s\n", h, classes, testfiles, nf, churn, subj
}
$1 ~ /^C$/ { flush(); h=$2; subj=$3; classes=""; testfiles=""; nf=0; churn=0; next }
NF>=3 {
  f=$3; a=($1=="-"?0:$1); d=($2=="-"?0:$2)
  c=cls(f); if (index(classes,c"|")==0) classes=classes c "|"
  if (c=="TEST") testfiles=testfiles f " "
  nf++; churn+=a+d
}
END { flush() }
' > "$TMP/recs"

total=$(grep -c . "$TMP/recs")
echo "non-merge commits with a diff: $total"

# ---- pass 2: line-level literal check for TEST files in candidate commits -----
# candidate = has DATA, has TEST, has no LOGIC.  For those, ask whether every
# changed line in every touched _test.go is a literal-only line.
: > "$TMP/literal"
while IFS=$'\t' read -r h classes testfiles nf churn subj; do
  case "$classes" in
    *LOGIC*) continue ;;
  esac
  case "$classes" in
    *TEST*) ;;
    *) continue ;;
  esac
  ok=1
  for f in $testfiles; do
    bad=$(git show -U0 --format='' --no-renames "$h" -- "$f" |
      grep -E '^[+-]' | grep -vE '^(\+\+\+|---)' | sed 's/^.//' |
      sed 's/^[[:space:]]*//; s/[[:space:]]*$//' |
      grep -vE '^$' | grep -vE '^//' |
      grep -cvE '^("[^"]*"|[A-Za-z_][A-Za-z0-9_.]*)[[:space:]]*:[[:space:]]*(-?[0-9]+|"[^"]*"|true|false|nil)?,?$|^-?[0-9]+,?$|^"[^"]*",?$|^[{}(),]+$|^(const|var)?[[:space:]]*[A-Za-z_][A-Za-z0-9_]*[[:space:]]*(=|:=)[[:space:]]*(-?[0-9]+|"[^"]*")$')
    [ "$bad" -gt 0 ] && { ok=0; break; }
  done
  [ "$ok" = 1 ] && echo "$h" >> "$TMP/literal"
done < "$TMP/recs"
nlit=$(grep -c . "$TMP/literal" || true)
echo "commits whose only non-data change is literal-only test lines: $nlit"
echo

# ---- flags --------------------------------------------------------------------
awk -F'\t' -v litfile="$TMP/literal" '
BEGIN { while ((getline l < litfile) > 0) lit[l]=1 }
{
  h=$1; classes=$2; nf=$4; churn=$5; subj=$6
  data = index(classes,"DATA|")>0
  doc  = index(classes,"DOC|")>0
  test = index(classes,"TEST|")>0
  logi = index(classes,"LOGIC|")>0
  d1 = (data && !doc && !test && !logi)
  d2 = (data && !test && !logi)
  d3 = (data && !logi && (!test || (h in lit)))
  m  = (tolower(subj) ~ /repin|re-pin|refreeze|re-freeze|rebaseline|re-baseline|pinned|\<pin\>|refresh.*(golden|ledger|expect|count)|update.*(golden|ledger|expectation|census|count)|regenerate/)
  d5 = data
  print NR"\t"d1"\t"d2"\t"d3"\t"m"\t"d5"\t"nf"\t"churn"\t"h"\t"subj
}' "$TMP/recs" > "$TMP/flags"

report() {
  head -n "$1" "$TMP/flags" | awk -F'\t' -v w="$1" -v tot="$total" '
    {n++; a+=$2; b+=$3; c+=$4; m+=$5; e+=$6}
    END{ printf "last %-5s n=%-5d  D1 %3d (%4.1f%%)  D2 %3d (%4.1f%%)  D3 %3d (%4.1f%%)  D4msg %3d (%4.1f%%)  D5touch %3d (%4.1f%%)\n",
        (w>=tot?"all":w), n, a,100*a/n, b,100*b/n, c,100*c/n, m,100*m/n, e,100*e/n }'
}
echo "== rate by window (newest first) =="
for w in 60 120 250 500 100000; do report $w; done
echo

echo "== non-overlapping buckets of 100 commits, newest first (accelerating?) =="
awk -F'\t' '{b=int(($1-1)/100); n[b]++; d1[b]+=$2; d3[b]+=$4; d5[b]+=$6; last=b}
  END{for(i=0;i<=last;i++) printf "commits %4d-%-4d n=%-4d D1 %2d (%4.1f%%)  D3 %2d (%4.1f%%)  D5 %2d (%4.1f%%)\n",
      i*100+1,(i+1)*100,n[i],d1[i],100*d1[i]/n[i],d3[i],100*d3[i]/n[i],d5[i],100*d5[i]/n[i]}' "$TMP/flags"
echo

echo "== cost per pin commit =="
for col in 2 3 4; do
  awk -F'\t' -v c=$col '$c==1{n++; f+=$7; ch+=$8; if($7>mf)mf=$7; if($8>mc)mc=$8}
    END{ lbl=(c==2?"D1":(c==3?"D2":"D3"));
         if(n) printf "%s: n=%d  mean files=%.1f (max %d)  mean churn=%.1f lines (max %d)\n", lbl,n,f/n,mf,ch/n,mc;
         else  printf "%s: n=0 -- NOT-FOUND, no cost to report\n", lbl }' "$TMP/flags"
done
echo

echo "== churn share: lines changed in pinned DATA files vs all lines (whole history) =="
git log --no-merges --format='' --numstat --no-renames | awk -F'\t' '
  NF>=3 { f=$3; a=($1=="-"?0:$1); d=($2=="-"?0:$2); t=a+d; all+=t;
    if (f ~ /\.gen\.go$/ || f ~ /(^|\/)testdata\// || f ~ /\.(golden|txtar|ledger\.json)$/ ||
        f ~ /^docs\/specs\/.*\.json$/ || f ~ /^internal\/(cryptokit|coreaidelegates)\/.*\.json$/) pin+=t }
  END{ printf "pin lines=%d  all lines=%d  share=%.1f%%\n", pin, all, 100*pin/all }'
echo

echo "== D3 pin commits, newest first (for audit) =="
awk -F'\t' '$4==1{printf "%s files=%-3s churn=%-5s %s\n", substr($9,1,12), $7, $8, $10}' "$TMP/flags" | head -40
echo
echo "== D4 message-grep hits that are NOT D3 (proxy false positives) =="
awk -F'\t' '$5==1 && $4==0{printf "%s %s\n", substr($9,1,12), $10}' "$TMP/flags" | head -20

#!/bin/bash
# nlmaudit.sh syncs swiftgo and the Swift reference sources into a NotebookLM
# notebook and asks it for leads.
#
# Doctrine, learned the hard way:
#
#	This tool suggests. It does not find.
#
#	Every claim it returns needs an independent local witness -- a test that
#	fails, a symbol that resolves, a grep that finds the quoted text in the
#	checkout -- before it is treated as real. The answer alone is never
#	evidence. A round once invented a bounds guard that is not in the tree,
#	argued across three paragraphs that the invented guard was dead code,
#	cited sources for it, and recommended deleting it. Nothing in the answer
#	distinguished that from a true finding; only the checkout did.
#
#	An unanswered question is NO RESULT. Not a retry that eventually
#	passes, not a clean vote, not silence to be read as "nothing found".
#	Coverage is reported per numbered question and fails toward unanswered.
#
#	Execution properties -- reachability, lifetime, ordering, whether a test
#	has teeth -- belong to mutation and revert tests run locally, not here.
#
# Usage:
#	nlmaudit.sh sync            re-upload changed files only
#	nlmaudit.sh ask [name...]   run questions (default: all)
#	nlmaudit.sh                 sync, then ask
#
# Questions live in questions/*.txt next to this script; the file name is the
# question name. Answers land in $NLMAUDIT_OUT (default ~/tmp/nlmaudit).
#
# The notebook is set by NLMAUDIT_NOTEBOOK; the Swift checkout by SWIFT_SRC.

set -euo pipefail

notebook=${NLMAUDIT_NOTEBOOK:-d8b61635-8ffd-4da7-97d2-6d2359e4a308}
swift=${SWIFT_SRC:-$HOME/go/src/github.com/swiftlang/swift}
out=${NLMAUDIT_OUT:-$HOME/tmp/nlmaudit}

# NLM must be a build with 4fbb25dc; see grounded below. v0.1.1 and earlier
# drop citations on any long answer.
nlm=${NLM:-nlm}

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)

sync() {
	if [ ! -d "$swift" ]; then
		echo "nlmaudit: no Swift checkout at $swift; set SWIFT_SRC" >&2
		exit 1
	fi

	echo "nlmaudit: syncing swiftgo"
	"$nlm" sync "$notebook" "$repo" --name swiftgo

	# Each slice below answers a specific spec. Adding a slice costs notebook
	# context, so add one only when a spec asks a question it can settle.
	cd "$swift"

	echo "nlmaudit: syncing swift ABI reference"
	"$nlm" sync "$notebook" docs/ABI --name "swift: docs/ABI"
	"$nlm" sync "$notebook" include/swift/ABI --name "swift: include/swift/ABI"
	"$nlm" sync "$notebook" include/swift/Demangling --name "swift: include/swift/Demangling"
	"$nlm" sync "$notebook" stdlib/public/runtime --name "swift: stdlib/public/runtime"

	echo "nlmaudit: syncing swift prose docs"
	"$nlm" sync "$notebook" \
		docs/LibraryEvolution.rst docs/LibraryEvolutionManifesto.md \
		docs/ABIStabilityManifesto.md docs/Runtime.md \
		docs/ErrorHandling.md docs/ErrorHandlingRationale.md \
		docs/DynamicCasting.md docs/ObjCInterop.md \
		docs/HowSwiftImportsCAPIs.md docs/CToSwiftNameTranslation.md \
		docs/Lexicon.md docs/WeakReferences.md docs/OwnershipManifesto.md \
		docs/StringManifesto.md docs/StringDesign.rst docs/Arrays.md \
		docs/LogicalObjects.md docs/StoredAndComputedVariables.rst \
		docs/Modules.md docs/Serialization.md docs/MutationModel.rst \
		docs/StandardLibraryProgrammersManual.md \
		--name "swift: docs (resilience, runtime, ownership, stdlib)"

	echo "nlmaudit: syncing mangling"
	"$nlm" sync "$notebook" lib/Demangling lib/AST/ASTMangler.cpp \
		--name "swift: lib/Demangling + ASTMangler"

	echo "nlmaudit: syncing IRGen call lowering"
	"$nlm" sync "$notebook" \
		lib/IRGen/GenCall.cpp lib/IRGen/GenCall.h \
		lib/IRGen/GenType.cpp lib/IRGen/GenType.h \
		lib/IRGen/GenEnum.cpp lib/IRGen/GenEnum.h \
		lib/IRGen/GenExistential.cpp lib/IRGen/GenExistential.h \
		lib/IRGen/GenStruct.cpp lib/IRGen/GenStruct.h \
		lib/IRGen/GenTuple.cpp lib/IRGen/GenTuple.h \
		lib/IRGen/GenClass.cpp lib/IRGen/GenClass.h \
		lib/IRGen/GenValueWitness.cpp lib/IRGen/GenValueWitness.h \
		lib/IRGen/GenOpaque.cpp lib/IRGen/GenOpaque.h \
		lib/IRGen/GenProto.cpp lib/IRGen/GenProto.h \
		lib/IRGen/GenFunc.cpp lib/IRGen/GenFunc.h \
		lib/IRGen/GenHeap.cpp lib/IRGen/GenHeap.h \
		lib/IRGen/GenPointerAuth.cpp lib/IRGen/GenPointerAuth.h \
		--name "swift: lib/IRGen (call lowering, layout, witnesses)"

	echo "nlmaudit: syncing .swiftinterface printing"
	"$nlm" sync "$notebook" \
		lib/Frontend/ModuleInterfaceSupport.cpp \
		lib/Frontend/ModuleInterfaceBuilder.cpp lib/Frontend/ModuleInterfaceBuilder.h \
		lib/Frontend/ModuleInterfaceLoader.cpp \
		lib/AST/ASTPrinter.cpp include/swift/AST/PrintOptions.h \
		--name "swift: .swiftinterface printing"

	echo "nlmaudit: syncing stdlib core types"
	"$nlm" sync "$notebook" \
		stdlib/public/core/String*.swift stdlib/public/core/Array*.swift \
		stdlib/public/core/ContiguousArray*.swift stdlib/public/core/Substring.swift \
		stdlib/public/core/Optional.swift stdlib/public/core/Pointer.swift \
		stdlib/public/core/UnsafeRawPointer.swift stdlib/public/core/UnsafePointer.swift \
		--name "swift: stdlib/public/core (String, Array, Optional, pointers)"

	echo "nlmaudit: syncing concurrency runtime"
	"$nlm" sync "$notebook" \
		stdlib/public/Concurrency/Task.cpp stdlib/public/Concurrency/TaskPrivate.h \
		stdlib/public/Concurrency/Actor.cpp stdlib/public/Concurrency/GlobalExecutor.cpp \
		stdlib/public/Concurrency/ExecutorImpl.h stdlib/public/Concurrency/Error.cpp \
		lib/IRGen/GenConcurrency.cpp \
		--name "swift: concurrency runtime (task enqueue, async ABI)"
}

# cited reports whether an answer carried any citation events.
#
# This is an ATTRIBUTE of an answer, not a verdict on it, and never a reason to
# discard one. The two were conflated once: a 57KB answer with real content was
# thrown away because its ndjson carried no citation phase, and the empty retry
# that replaced it was kept. Usability decides what is kept; citations are
# reported alongside. Note also that a citation is not grounding -- the round
# that invented a bounds guard cited sources for it. Presence of citations
# raises no claim above the local-witness bar.
#
# Reliable only on a build with 4fbb25dc. Before it, a long answer trips a
# scanner cap, falls back to a non-streaming path, and that path emits no
# citations at all -- so every long answer looks uncited. Set NLM to a main
# build if you want this attribute to mean anything.
cited() {
	python3 - "$1" <<-'EOF'
		import json, sys
		n = 0
		for line in open(sys.argv[1]):
		    line = line.strip()
		    if not line:
		        continue
		    try:
		        if json.loads(line).get("phase") == "citation":
		            n += 1
		    except ValueError:
		        pass
		sys.exit(0 if n else 1)
	EOF
}

# answerText extracts the prose from the citation stream.
answerText() {
	python3 - "$1" <<-'EOF'
		import json, sys
		for line in open(sys.argv[1]):
		    line = line.strip()
		    if not line:
		        continue
		    try:
		        o = json.loads(line)
		    except ValueError:
		        continue
		    if o.get("phase") in ("answer", "fallback"):
		        sys.stdout.write(o.get("text", ""))
	EOF
}

# unusable reports whether an answer is a session failure rather than a result.
# Three shapes have been observed: an empty body, a scanner error on a long
# answer, and -- after a credential refresh -- prose explaining that no sources
# are selected, while nlm source list showed all of them enabled. The third is
# the dangerous one: it reads as a finding about the repository. All three are
# fixed by asking again, so the tell is worth encoding rather than remembering.
unusable() {
	local f=$1
	[ -s "$f" ] || return 0
	grep -qi 'sources are currently\|not selected\|no sources\|returned no passages\|no passages or content\|token too long\|empty response' "$f" && return 0
	looping "$f"
}

# looping reports whether an answer is the same text restarted over and over.
# A 48KB answer once turned out to be about 6KB repeated eight times, each copy
# cut mid-sentence and spliced into the next at a token boundary. It reads as
# substantial and is not: 308 long lines, 90 of them distinct.
#
# Measure the ratio rather than hunting for a repeated probe line, since the
# splices fall mid-sentence and the copies are not identical line for line.
# Prose restates itself a little, so allow that; half the lines being duplicates
# is not restatement. Answers shorter than a few dozen lines are exempt, where
# the ratio says more about length than about looping.
looping() {
	local f=$1 total unique
	total=$(awk 'length($0) > 40' "$f" | wc -l)
	[ "$total" -ge 40 ] || return 1
	unique=$(awk 'length($0) > 40' "$f" | sort -u | wc -l)
	[ $((unique * 2)) -lt "$total" ]
}

# coverage prints one line per numbered question in a question file:
#
#	ANSWERED   3  which tests would still pass if ...
#	UNANSWERED 5  which external ABI constants ...
#
# and exits nonzero if any question is unanswered. Rounds have quietly answered
# two of five questions and read as clean, including the round that skipped the
# only question shape that has ever produced a real defect. Silence about a
# question is not a negative result; it is no result, and it has to be visible.
#
# The heuristic is deliberately dumb: a question counts as addressed only if the
# answer both refers to its number and repeats enough of its distinctive terms.
# It MUST fail toward UNANSWERED when unsure, and it does -- that direction is
# deliberate. A false UNANSWERED costs a human one read of the answer; a false
# ANSWERED costs a silently dropped question, which is the failure this exists
# to catch. Do not "improve" it into something that guesses generously.
coverage() {
	python3 - "$1" "$2" <<-'EOF'
		import re, sys

		questions = []
		for para in re.split(r"\n(?=\d+\.\s)", open(sys.argv[1]).read()):
		    m = re.match(r"(\d+)\.\s+(.*)", para, re.S)
		    if m:
		        questions.append((m.group(1), " ".join(m.group(2).split())))

		answer = open(sys.argv[2]).read().lower()

		# Terms distinctive enough that an answer repeating them is plausibly
		# about this question. Short and common words carry no signal.
		stop = set("""about across after against because before between should
		would could which where whether their there these those under using
		verify verified locally answer question source sources swift swiftgo
		notebook please every never always"""
		           .split())

		bad = 0
		for num, text in questions:
		    terms = {w for w in re.findall(r"[a-zA-Z_][a-zA-Z0-9_.]{5,}", text.lower())
		             if w not in stop}
		    hits = sum(1 for t in terms if t in answer)
		    numbered = re.search(r"(?m)(^|[(\[#*\s])%s[.):\]]" % num, answer) is not None
		    need = 3 if len(terms) >= 4 else len(terms)
		    ok = numbered and terms and hits >= need
		    print("%-10s %s  %s" % ("ANSWERED" if ok else "UNANSWERED", num,
		                            text[:60]))
		    bad += 0 if ok else 1
		sys.exit(1 if bad else 0)
	EOF
}

ask() {
	mkdir -p "$out"
	local failed= uncovered=

	# Refresh credentials first. generate-chat enumerates the notebook's
	# sources through an RPC that needs a live token; when that call fails
	# it is swallowed and the chat runs with no sources at all, which comes
	# back as an authoritative answer explaining that no sources are
	# selected. Any command that re-authenticates closes the window.
	"$nlm" source list "$notebook" >/dev/null 2>&1 || true

	for name in "$@"; do
		q=$here/questions/$name.txt
		if [ ! -f "$q" ]; then
			echo "nlmaudit: no question named $name" >&2
			exit 1
		fi
		# Each attempt writes to its own file. A retry that comes back
		# empty must not overwrite a usable earlier answer: the first
		# attempt once returned 57KB and the two retries returned
		# nothing, which left only the empty file behind.
		ok=
		for attempt in 1 2 3; do
			echo "nlmaudit: asking $name (attempt $attempt)"
			"$nlm" generate-chat --citations json --prompt-file "$q" \
				"$notebook" >"$out/$name.$attempt.ndjson" 2>/dev/null || true
			answerText "$out/$name.$attempt.ndjson" >"$out/$name.$attempt.md"
			# Usability alone decides whether to keep an answer.
			# Missing citations are recorded below, never retried
			# for: retrying an answer that had content and no
			# citations is how a good answer got replaced by an
			# empty one.
			if ! unusable "$out/$name.$attempt.md"; then
				ok=$attempt
				break
			fi
			echo "nlmaudit: $name attempt $attempt came back unusable" >&2
		done

		# Fall back to the longest attempt; all three were unusable,
		# but keeping the largest leaves something to look at.
		if [ -z "$ok" ]; then
			ok=$(for a in 1 2 3; do
				printf '%s %s\n' "$(wc -c <"$out/$name.$a.md" 2>/dev/null || echo 0)" "$a"
			done | sort -rn | head -1 | cut -d' ' -f2)
			if [ ! -s "$out/$name.$ok.md" ]; then
				echo "nlmaudit: $name returned nothing three times" >&2
				failed="$failed $name"
				continue
			fi
			echo "nlmaudit: $name was unusable three times; keeping attempt $ok to look at" >&2
		fi
		cp "$out/$name.$ok.md" "$out/$name.md"

		# Citation presence is an attribute reported next to the
		# answer, kept separate from usability above and from coverage
		# below. None of the three implies another, and an answer can
		# be usable, cited and completely invented.
		if cited "$out/$name.$ok.ndjson"; then
			echo "nlmaudit: wrote $out/$name.md (attempt $ok, cited)"
		else
			echo "nlmaudit: wrote $out/$name.md (attempt $ok, NO CITATIONS)"
		fi

		echo "nlmaudit: coverage for $name"
		coverage "$q" "$out/$name.md" | sed 's/^/    /' || uncovered="$uncovered $name"
	done

	# Report failures at the end rather than aborting on the first one, so
	# one bad question does not cost the answers to the others.
	if [ -n "$uncovered" ]; then
		echo "nlmaudit: NO RESULT for questions left unanswered in:$uncovered" >&2
		echo "nlmaudit: an unanswered question is not a negative finding" >&2
	fi
	if [ -n "$failed" ]; then
		echo "nlmaudit: no usable answer for:$failed" >&2
		return 1
	fi
	[ -z "$uncovered" ]
}

names() {
	for q in "$here"/questions/*.txt; do
		basename "$q" .txt
	done
}

case ${1-all} in
sync)
	sync
	;;
ask)
	shift
	if [ $# -eq 0 ]; then
		set -- $(names)
	fi
	ask "$@"
	;;
all)
	sync
	ask $(names)
	;;
*)
	echo "usage: nlmaudit.sh [sync | ask [name...]]" >&2
	exit 2
	;;
esac

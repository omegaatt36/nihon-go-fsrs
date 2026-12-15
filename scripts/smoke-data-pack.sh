#!/usr/bin/env bash
# Smoke-test a generated Data Pack: check its files, start the web binary on
# it with a throwaway database, and confirm the app serves the pack's content.
#
# Usage: scripts/smoke-data-pack.sh <web-binary> <data-dir>
#
# The MIN_* variables set the floor each count must reach. The defaults fit a
# full `task pack-open` build; lower them to try the script on a small pack.
set -euo pipefail

if [[ $# -ne 2 ]]; then
	echo "usage: $0 <web-binary> <data-dir>" >&2
	exit 2
fi
web_bin=$1
data_dir=$2

min_words=${MIN_WORDS:-5000}
min_kanji=${MIN_KANJI:-1500}
min_particles=${MIN_PARTICLES:-200}
min_cloze=${MIN_CLOZE:-200}
min_grammar=${MIN_GRAMMAR:-10}
port=${SMOKE_PORT:-17003}
base="http://127.0.0.1:${port}"

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

require_at_least() {
	local name=$1 got=$2 want=$3
	if ((got < want)); then
		fail "$name: got $got, want at least $want"
	fi
	echo "ok: $name = $got (>= $want)"
}

# A malformed or truncated file is the most likely upstream breakage, so parse
# every file before starting the app.
for f in words.json kanji.json particles.json cloze.json grammar-examples.json; do
	[[ -s "$data_dir/$f" ]] || fail "$data_dir/$f is missing or empty"
	jq -e 'type == "array"' "$data_dir/$f" >/dev/null || fail "$f is not a JSON array"
done
[[ -s "$data_dir/ATTRIBUTION.md" ]] || fail "$data_dir/ATTRIBUTION.md is missing or empty"

require_at_least "words.json entries" "$(jq length "$data_dir/words.json")" "$min_words"
require_at_least "kanji.json entries" "$(jq length "$data_dir/kanji.json")" "$min_kanji"
require_at_least "particles.json entries" "$(jq length "$data_dir/particles.json")" "$min_particles"
require_at_least "cloze.json entries" "$(jq length "$data_dir/cloze.json")" "$min_cloze"

work=$(mktemp -d)
log="$work/web.log"
"$web_bin" \
	--ui-listen="127.0.0.1:${port}" \
	--db-path=":memory:" \
	--data-dir="$data_dir" \
	--local-user-id=1 >"$log" 2>&1 &
pid=$!
cleanup() {
	kill "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT
show_log() {
	echo "--- web log (last 50 lines) ---" >&2
	tail -n 50 "$log" >&2 || true
}

for _ in $(seq 1 60); do
	if curl -fsS "$base/ui/health" >/dev/null 2>&1; then
		break
	fi
	if ! kill -0 "$pid" 2>/dev/null; then
		show_log
		fail "web binary exited while loading the pack"
	fi
	sleep 1
done
curl -fsS "$base/ui/health" >/dev/null || {
	show_log
	fail "web binary did not answer /ui/health within 60s"
}
echo "ok: app started on the pack"

about=$(curl -fsS "$base/ui/api/about")
for f in words.json kanji.json particles.json cloze.json grammar-examples.json; do
	jq -e --arg f "$f" '.data.PackFiles | index($f) != null' <<<"$about" >/dev/null ||
		fail "the app did not load $f (PackFiles: $(jq -c .data.PackFiles <<<"$about"))"
done
jq -e '.data.PackAttribution | length > 0' <<<"$about" >/dev/null || fail "the app serves no pack attribution"
require_at_least "words served" "$(jq .data.Words <<<"$about")" "$min_words"
require_at_least "kanji served" "$(jq .data.Kanji <<<"$about")" "$min_kanji"
require_at_least "grammar points with pack sentences" "$(jq .data.Grammar <<<"$about")" "$min_grammar"

jar="$work/cookies"
curl -fsS -c "$jar" -X POST "$base/ui/api/auth?local=true" | jq -e '.authorized == true' >/dev/null ||
	fail "local sign-in failed"

# Particle and cloze questions only exist with a pack, so a 200 here shows the
# pack's sentences reached the question engines.
for kind in vocab kanji particle cloze; do
	body="$work/quiz-$kind.json"
	code=$(curl -sS -b "$jar" -o "$body" -w '%{http_code}' "$base/ui/api/quiz?kind=$kind")
	if [[ "$code" != "200" ]] || ! jq -e '.data.Prompt != null and (.data.Options | length) > 1' "$body" >/dev/null 2>&1; then
		show_log
		fail "quiz kind=$kind: HTTP $code: $(head -c 300 "$body")"
	fi
	echo "ok: quiz kind=$kind serves a question"
done

echo "PASS: $data_dir"

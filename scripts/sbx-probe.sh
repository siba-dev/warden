#!/usr/bin/env bash
# sbx-probe.sh: checks the sbx behaviour that docs/sandbox-sync.md relies on.
#
# Usage: scripts/sbx-probe.sh KIT_DIR [SANDBOX] [REMOTE_KIT]
#
#   KIT_DIR     a local mixin kit directory (it is copied; the original is never changed),
#               for example scripts/probe-kit
#   SANDBOX     optional: a sandbox that uses that kit; its kit images are traced back to source tags
#   REMOTE_KIT  optional: a registry kit to look for a digest in (default: sbx/claude)
#
# For step 4, create a sandbox with that kit first:
#   sbx create --name warden-probe claude . --kit ./scripts/probe-kit
#
# Needs sbx (signed in, daemon running) and jq. Running it may add sbx-kit-src images to
# sbx's local store (see `sbx template ls`); `sbx template prune` removes unused ones.
set -euo pipefail

if [ $# -lt 1 ]; then
	sed -n '2,/^set /p' "$0" | grep '^#' | sed 's/^# \{0,1\}//'
	exit 2
fi
kit_dir=$1
sandbox=${2:-}
remote=${3:-sbx/claude}

for tool in sbx jq; do
	command -v "$tool" >/dev/null || {
		echo "missing: $tool" >&2
		exit 1
	}
done
[ -d "$kit_dir" ] || {
	echo "not a directory: $kit_dir" >&2
	exit 1
}

pass=0
fail=0
ok() {
	echo "  PASS  $*"
	pass=$((pass + 1))
}
bad() {
	echo "  FAIL  $*"
	fail=$((fail + 1))
}
info() { echo "        $*"; }

# image_of DIR [extra flags]: the sandbox.image that `sbx kit inspect` reports, or "" on error.
image_of() {
	local dir=$1
	shift
	sbx --no-input kit inspect "$dir" --json "$@" 2>/dev/null | jq -r '.sandbox.image // ""' || true
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
copy="$work/$(basename "$kit_dir")"
cp -R "$kit_dir" "$copy"

echo "1. Local kit: sbx kit inspect reports a source image tag"
orig=$(image_of "$kit_dir")
if [ -n "$orig" ]; then ok "online:  $orig"; else bad "online: no .sandbox.image"; fi
offline=$(image_of "$kit_dir" --offline)
if [ -n "$offline" ]; then
	if [ "$offline" = "$orig" ]; then ok "offline gives the same tag"; else bad "offline differs: $offline"; fi
else
	info "offline: no .sandbox.image, as expected since v0.55.0 (the check needs the daemon)"
fi

echo
echo "2. The tag depends on the contents, not on the path or mtimes"
copied=$(image_of "$copy")
if [ "$copied" = "$orig" ]; then ok "a copy elsewhere has the same tag"; else bad "a copy has another tag: $copied"; fi

find "$copy" -type f -exec touch {} +
touched=$(image_of "$copy")
if [ "$touched" = "$orig" ]; then ok "touching every file keeps the tag"; else bad "touch changed the tag: $touched"; fi

echo "# warden probe" >"$copy/warden-probe.txt"
added=$(image_of "$copy")
if [ -n "$added" ] && [ "$added" != "$orig" ]; then ok "adding a file changes the tag: $added"; else bad "adding a file kept the tag"; fi
rm "$copy/warden-probe.txt"

# Prefer a content file over the descriptor or the Dockerfile, so the check covers files sbx only copies.
some=$(find "$copy" -type f ! -name '*.yaml' ! -name '*.yml' ! -name '*.dockerfile' | sort | head -n 1)
[ -n "$some" ] || some=$(find "$copy" -type f ! -name 'spec.yaml' | sort | head -n 1)
if [ -n "$some" ]; then
	echo "# warden probe" >>"$some"
	edited=$(image_of "$copy")
	if [ -n "$edited" ] && [ "$edited" != "$orig" ]; then ok "editing ${some#"$copy"/} changes the tag"; else bad "editing ${some#"$copy"/} kept the tag"; fi
else
	info "skipped: the kit has no file besides spec.yaml to edit"
fi

echo
echo "3. Remote kit: does sbx kit inspect $remote show a digest?"
remote_json=$(sbx --no-input kit inspect "$remote" --json 2>&1 || true)
digests=$(printf '%s' "$remote_json" | grep -oE 'sha256:[0-9a-f]{64}' | sort -u || true)
if [ -n "$digests" ]; then
	ok "found digest(s):"
	printf '%s\n' "$digests" | sed 's/^/          /'
else
	bad "no sha256 digest in the output"
	printf '%s\n' "$remote_json" | head -n 20 | sed 's/^/          /'
fi

if [ -n "$sandbox" ]; then
	echo
	echo "4. Sandbox $sandbox: trace each kit image back to its source tag"
	inspect=$(sbx --no-input inspect "$sandbox" --json)
	templates=$(sbx --no-input template ls --json)
	image=$(printf '%s' "$inspect" | jq -r '.image')
	info "image: $image"
	info "kits:  $(printf '%s' "$inspect" | jq -c '.kits')"
	base=${image##*:}
	found=0
	while IFS=$'\t' read -r tag digest; do
		[ -n "$tag" ] || continue
		found=1
		src=$(printf '%s' "$templates" | jq -r --arg d "$digest" \
			'[.[] | select(.digest == $d and (.repository | endswith("/sbx-kit-src"))) | .tag] | join(", ")')
		info "$tag  ${digest:0:19}  ->  ${src:-(not a local kit)}"
		if [ -n "$src" ] && [ -n "$orig" ]; then
			# Several source tags can share one built image (a changed file the build never
			# copies), so compare the built digest of the kit on disk, not the tag.
			now=$(printf '%s' "$templates" | jq -r --arg t "${orig#sbx-kit-src:}" \
				'[.[] | select((.repository | endswith("/sbx-kit-src")) and .tag == $t) | .digest][0] // ""')
			if [ -z "$now" ]; then
				info "$tag: the kit on disk ($orig) has no built image yet"
			elif [ "$now" = "$digest" ]; then
				ok "$tag has the same digest as the kit on disk ($orig)"
			else
				info "$tag differs from the kit on disk ($orig is ${now:0:19})"
			fi
		fi
	done < <(printf '%s' "$templates" | jq -r --arg b "$base" \
		'.[] | select(.tag | test("^" + $b + "-kit-[0-9]+$")) | [.tag, .digest] | @tsv' | sort -t- -k3 -n)
	if [ "$found" = 1 ]; then ok "found the -kit-N images for $base"; else bad "no $base-kit-N images in sbx template ls"; fi
fi

echo
version=$(sbx version 2>/dev/null | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' | head -n 1 || true)
echo "$pass passed, $fail failed  (sbx ${version:-?})"
[ "$fail" = 0 ]

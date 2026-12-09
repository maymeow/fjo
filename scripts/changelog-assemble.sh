#!/usr/bin/env bash
# Checks the changelog fragments in changelog/ and folds them into a release.
#
# Usage:
#   scripts/changelog-assemble.sh --check [root]
#   scripts/changelog-assemble.sh <version> [root]
#
# --check validates every fragment and exits 1 on the first bad one.
# <version> (X.Y.Z, optional leading v) writes a "## [X.Y.Z] - date" section
# into CHANGELOG.md from changelog/<slug>.<type>.md, adds the compare links,
# moves changelog/dev/<slug>.md into docs/CHANGELOG.txt and deletes the
# fragments. CHANGELOG_DATE (YYYY-MM-DD) overrides today's date.
set -euo pipefail

usage() {
	echo "usage: $0 --check [root] | $0 <version> [root]" >&2
	exit 2
}

[ $# -ge 1 ] && [ $# -le 2 ] || usage
mode="$1"
root="${2:-$(cd "$(dirname "$0")/.." && pwd)}"

types="added changed fixed removed"
user_name_re='^[a-z0-9][a-z0-9-]*\.(added|changed|fixed|removed)\.md$'
dev_name_re='^[a-z0-9][a-z0-9-]*\.md$'
dev_head_re='^## [0-9]{4}-[0-9]{2}-[0-9]{2} — .+'

problems=0
tmp=""
trap '[ -z "$tmp" ] || rm -rf "$tmp"' EXIT
problem() {
	echo "changelog: $*" >&2
	problems=$((problems + 1))
}

first_text_line() {
	grep -m1 '[^[:space:]]' "$1" || true
}

check_user_fragment() {
	local file="$1" name first
	name="$(basename "$file")"
	if [ ! -f "$file" ] || ! [[ $name =~ $user_name_re ]]; then
		problem "changelog/$name: expected <slug>.<added|changed|fixed|removed>.md (lowercase letters, digits, dashes)"
		return
	fi
	first="$(first_text_line "$file")"
	if [[ $first != "- "* ]]; then
		problem "changelog/$name: must start with a '- ' bullet"
	fi
}

check_dev_fragment() {
	local file="$1" name first lines
	name="$(basename "$file")"
	if ! [[ $name =~ $dev_name_re ]]; then
		problem "changelog/dev/$name: expected <slug>.md (lowercase letters, digits, dashes)"
		return
	fi
	first="$(first_text_line "$file")"
	if ! [[ $first =~ $dev_head_re ]]; then
		problem "changelog/dev/$name: first line must be '## YYYY-MM-DD — <title>'"
		return
	fi
	lines="$(grep -c '[^[:space:]]' "$file" || true)"
	if [ "$lines" -lt 2 ]; then
		problem "changelog/dev/$name: needs content below the heading"
	fi
}

check_all() {
	local entry name
	for entry in "$root"/changelog/* "$root"/changelog/.[!.]*; do
		[ -e "$entry" ] || continue
		name="$(basename "$entry")"
		case "$name" in
		README.md | .gitkeep | dev) ;;
		*) check_user_fragment "$entry" ;;
		esac
	done
	for entry in "$root"/changelog/dev/* "$root"/changelog/dev/.[!.]*; do
		[ -e "$entry" ] || continue
		name="$(basename "$entry")"
		[ "$name" = ".gitkeep" ] && continue
		check_dev_fragment "$entry"
	done
	[ "$problems" -eq 0 ] || exit 1
}

type_heading() {
	case "$1" in
	added) echo "Added" ;;
	changed) echo "Changed" ;;
	fixed) echo "Fixed" ;;
	removed) echo "Removed" ;;
	esac
}

user_fragments_of() {
	local type="$1" file
	for file in "$root"/changelog/*."$type".md; do
		[ -f "$file" ] && echo "$file"
	done
	return 0
}

dev_fragments_by_date() {
	local file
	for file in "$root"/changelog/dev/*.md; do
		[ -f "$file" ] || continue
		printf '%s\t%s\n' "$(first_text_line "$file" | cut -c4-13)" "$file"
	done | sort -t "$(printf '\t')" -k1,1r -k2,2 | cut -f2
	return 0
}

unreleased_is_empty() {
	awk '
		/^## \[Unreleased\]/ { inside = 1; next }
		inside && (/^## \[/ || /^\[[^]]+\]: /) { exit }
		inside && /[^[:space:]]/ { found = 1 }
		END { exit found ? 1 : 0 }
	' "$root/CHANGELOG.md"
}

build_release_section() {
	local version="$1" date="$2" type file body
	printf '## [%s] - %s\n\n' "$version" "$date"
	for type in $types; do
		body=""
		while IFS= read -r file; do
			body="${body:+$body$'\n'}$(cat "$file")"
		done < <(user_fragments_of "$type")
		[ -n "$body" ] || continue
		printf '### %s\n\n%s\n\n' "$(type_heading "$type")" "$body"
	done
}

build_dev_block() {
	local file
	while IFS= read -r file; do
		[ -n "$file" ] || continue
		printf '%s\n\n---\n\n' "$(cat "$file")"
	done < <(dev_fragments_by_date)
}

write_changelog() {
	local version="$1" section_file="$2" out="$3"
	awk -v version="$version" -v section_file="$section_file" '
		/^## \[Unreleased\]/ { print; inside = 1; next }
		inside && /^## \[/ {
			while ((getline line < section_file) > 0) print line
			inside = 0
		}
		/^\[Unreleased\]: / {
			base = $2
			sub(/\/compare\/.*/, "", base)
			previous = $2
			sub(/.*\/compare\//, "", previous)
			sub(/\.\.\.HEAD$/, "", previous)
			print "[Unreleased]: " base "/compare/v" version "...HEAD"
			print "[" version "]: " base "/compare/" previous "...v" version
			next
		}
		{ print }
	' "$root/CHANGELOG.md" >"$out"
}

write_dev_log() {
	local block_file="$1" out="$2"
	awk -v block_file="$block_file" '
		!done && /^## / {
			while ((getline line < block_file) > 0) print line
			done = 1
		}
		{ print }
	' "$root/docs/CHANGELOG.txt" >"$out"
}

release() {
	local version="${mode#v}" date="${CHANGELOG_DATE:-$(date +%F)}" type file
	[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || usage
	[[ $date =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || {
		echo "changelog: CHANGELOG_DATE must be YYYY-MM-DD" >&2
		exit 2
	}
	check_all
	if grep -q "^## \[$version\]" "$root/CHANGELOG.md"; then
		echo "changelog: CHANGELOG.md already has a section for $version" >&2
		exit 1
	fi
	if ! grep -q '^\[Unreleased\]: .*/compare/.*\.\.\.HEAD$' "$root/CHANGELOG.md"; then
		echo "changelog: CHANGELOG.md has no [Unreleased] compare link" >&2
		exit 1
	fi
	if ! unreleased_is_empty; then
		echo "changelog: '## [Unreleased]' in CHANGELOG.md has entries; move them to changelog/ fragments" >&2
		exit 1
	fi
	if [ -z "$(user_fragments_of added)$(user_fragments_of changed)$(user_fragments_of fixed)$(user_fragments_of removed)" ]; then
		echo "changelog: no fragments in changelog/ to release" >&2
		exit 1
	fi

	tmp="$(mktemp -d)"
	build_release_section "$version" "$date" >"$tmp/section.md"
	build_dev_block >"$tmp/dev.txt"
	write_changelog "$version" "$tmp/section.md" "$tmp/CHANGELOG.md"
	if [ -s "$tmp/dev.txt" ]; then
		write_dev_log "$tmp/dev.txt" "$tmp/dev-log.txt"
	fi

	cp "$tmp/CHANGELOG.md" "$root/CHANGELOG.md"
	if [ -s "$tmp/dev.txt" ]; then
		cp "$tmp/dev-log.txt" "$root/docs/CHANGELOG.txt"
	fi
	for type in $types; do
		while IFS= read -r file; do
			rm -f "$file"
		done < <(user_fragments_of "$type")
	done
	for file in "$root"/changelog/dev/*.md; do
		[ -f "$file" ] && rm -f "$file"
	done
	echo "changelog: released $version"
}

case "$mode" in
--check) check_all ;;
-*) usage ;;
*) release ;;
esac

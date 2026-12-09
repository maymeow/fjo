#!/usr/bin/env bash
# Write .agent/task.md for one Phase 6 task: the shared rules plus the task
# section from docs/PHASE6-TASKS.md.
# Usage: scripts/agent-task.sh 6a
set -euo pipefail

cd "$(dirname "$0")/.."

src="docs/PHASE6-TASKS.md"
id="${1:-}"
case "$id" in
  6[a-e]) ;;
  *)
    echo "usage: scripts/agent-task.sh <6a|6b|6c|6d|6e>" >&2
    exit 2
    ;;
esac

shared="$(awk '/^## Shared reading/{p=1} /^---$/{if(p) exit} p' "$src")"
task="$(awk -v id="$id" '
  $0 ~ "^### " id " " {p=1; print; next}
  /^### /{p=0}
  /^---$/{if(p) p=0}
  p' "$src")"

if [ -z "$task" ]; then
  echo "no task '$id' in $src" >&2
  exit 1
fi

mkdir -p .agent
{
  echo "# Task $id"
  echo
  echo "Read this whole file, then follow the rules in AGENTS.md."
  echo
  echo "$task"
  echo
  echo "$shared"
} > .agent/task.md
echo "wrote .agent/task.md for task $id"

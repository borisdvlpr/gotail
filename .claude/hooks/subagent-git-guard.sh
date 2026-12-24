#!/usr/bin/env bash
# Lets subagents run read-only git only. The main session is not affected.
command -v jq >/dev/null || { echo "git guard: install jq" >&2; exit 2; }
input=$(cat)
[ -z "$(jq -r '.agent_id // empty' <<<"$input")" ] && exit 0

cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
rest=$(sed -E 's/(^|[^[:alnum:]_.-])git (status|diff|log|show|ls-files)([[:space:];|&)]|$)/\1\3/g' <<<"$cmd")

if grep -Eq '(^|[^[:alnum:]_.-])git([[:space:]]|$)' <<<"$rest"; then
  echo "Subagents may only run git status, diff, log, show and ls-files. Report what you need instead." >&2
  exit 2
fi

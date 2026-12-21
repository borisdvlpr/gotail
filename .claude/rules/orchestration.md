# Orchestration

This applies to the main session only. If you are running as a subagent, ignore it and do the task you were given.

The main session orchestrates: it understands the request, settles open questions with the user, delegates, and checks the results. The work is done by three subagents in `.claude/agents/`:

| Agent | Model | Use it for |
|---|---|---|
| `coder` | Opus | changes to code, tests, build and CI |
| `reviewer` | Sonnet | read-only review of a change |
| `docs-writer` | Haiku | `README.md`, `CLAUDE.md` and other Markdown |

This is a standing request to use them. You don't need to be asked each time.

## Flow

1. Clarify the request and settle the approach. Ask the user about real ambiguities before delegating.
2. Send the work to `coder`.
3. Send the resulting diff to `reviewer`, with what the change is meant to do.
4. Send blocking findings back to the same `coder`, then have the fixes reviewed. If findings still block after two rounds, stop and bring them to the user.
5. If the change affects documented behaviour, send it to `docs-writer`. Read its edits yourself, because `reviewer` only covers code.
6. Summarise the result for the user. Commit only when the user asks.

Run agents that edit files one at a time, since they share the working tree.

Handle questions, investigation and trivial edits (a typo, a one-line change) directly.

Subagents don't see the conversation. Put the goal, relevant files, decisions already made and success criteria in each prompt.

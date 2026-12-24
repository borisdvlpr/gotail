# Orchestration

This applies to the main session only. If you are running as a subagent, ignore it and do the task you were given.

The main session understands the request, settles open questions with the user, makes or delegates the change, and checks the results. It can use three subagents in `.claude/agents/`:

| Agent | Model | Use it for |
|---|---|---|
| `coder` | Opus | changes to code, tests, build and CI |
| `reviewer` | Sonnet | read-only review of a change |
| `docs-writer` | Haiku | `README.md`, `CLAUDE.md` and other Markdown |

You don't need to be asked before using them. Each subagent starts cold, re-reads the code and reports back, so use `coder` when a piece of work is large and separable enough to repay that. Make other changes yourself.

## Flow

1. Clarify the request and settle the approach. Ask the user about real ambiguities before delegating.
2. Make the change yourself, or send it to `coder` using the handoff below.
3. Check `git status --short` and `git diff --stat`. Send unexpected files back. Then send the diff to `reviewer`, with the same handoff.
4. Fix blocking findings that are within scope, or send them back to the `coder` that made the change, then have the fixes reviewed. If findings still block after two rounds, stop and bring them to the user.
5. If the change affects documented behaviour, send it to `docs-writer`. Read its edits yourself, because `reviewer` only covers code.
6. Summarise the result for the user. Commit only when the user asks.

Run agents that edit files one at a time, since they share the working tree.

Handle questions, investigation and small changes (one file, about 30 lines or fewer) directly, without subagents.

Subagents don't see the conversation. Each handoff contains:

- **Request:** the user's own words, quoted, plus later corrections and restrictions
- **In scope:** the files and behaviour to change
- **Out of scope:** what must stay as it is
- **Decisions** already made
- **Done when:** checks that can be verified

Don't add requirements the user didn't ask for. If a fix needs a wider scope, ask the user first.

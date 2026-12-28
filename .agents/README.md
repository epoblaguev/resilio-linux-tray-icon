# .agents/

Working context for AI coding agents (and humans) maintaining this repo —
the counterpart of the `.claude/` folder used in Claude Code projects.
Everything here is maintainer-facing: implementation details, hard-won
platform quirks, and the roadmap. The user-facing story lives in the
top-level `README.md`.

## Files

- `implementation.md` — architecture, Resilio API quirks, Fyne/systray/Plasma
  gotchas, icon/badge invariants, credentials, build & deploy workflow.
  Read this before touching `internal/resilio`, tray/menu/icon code, or the
  build scripts.
- `next-steps.md` — roadmap and known gaps.

## Conventions

- Update these files in the same commit as any change that alters behavior
  an implementer needs to know (new API quirks, renamed constants, changed
  invariants). Treat them as part of the code.
- Keep `README.md` user-facing; implementation details belong here, not there.
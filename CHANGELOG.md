# Changelog

All notable changes to noah. Versions follow [Semantic Versioning](https://semver.org); while noah is below 1.0 the storage format and commands may still change, and any schema change migrates your database automatically on first run.

## Unreleased

### Changed
- Issue templates (bug report, question); blank issues are off and security reports are pointed to `SECURITY.md`. The READMEs open with a collapsible table of contents.
- The optional model download in the README is now pinned to a fixed Hugging Face revision and verified with SHA-256; before it followed `main`.
- `SECURITY.md` (how to report a vulnerability, scope, supported versions). The README says that outside contributions are not accepted.

### Changed
- The session-start protocol now tells the agent that progress notes ("block F done, not pushed") are kind `note`, not `decision`. On a real project, 6 of the 8 agent notes injected at session start were progress logs saved as decisions; decisions rank first, so they took the budget from durable notes. Only the text changed: ranking, MCP tools and their cost are untouched. Measure on your own project with `noah review` before and after a few sessions.

### Added
- **`noah review`.** In a terminal it asks about each agent-written note with one key (approve, forget, view, skip, quit); `-every` covers all projects, `-list` only lists. It covers the agent-written notes that the next session start would inject into the current project's context without being asked (same budget and order as the hook), flagging `⚠` ones; `noah review -approve <id>` marks a note as read and accepted (trust `user`, so an agent can no longer overwrite it). CLI only, no MCP tool, no schema change, no new tool cost. Why: on a real database all 960 notes were trust `agent`, so reviewing everything is unrealistic, while what is injected unprompted per project is a few dozen notes.
- **`noah stale -code` (experimental, report only).** Lists notes that cite a project file that is missing, moved (exactly one file with that name exists elsewhere) or modified after the note was saved, by comparing the paths written in each note with the folder recorded for its space (`-root` checks one space against a folder you give). It reads file names and modification times only, runs no `git`, uses no network, and no hook or MCP tool runs it, so the six-tool cost cap and session start-up are untouched. New package `internal/coderefs`. Idea: a note about code can outlive the code. First run on a real database (two projects, 105 notes): "modified after the note" flagged 43 of 55 notes that cite files, mostly after a `git pull`, so it is now off by default (`-changed` brings it back, with a one-day margin); `node_modules` and `vendor` paths and elided paths (`lib/.../x.dart`) are ignored and dot folders such as `.husky/` are read. What remains is the missing and moved files; whether that is useful enough to keep is still being measured.
- **Save receipts and `noah verify`.** `mem_save` and `noah save` now end with `(receipt <12 hex characters>)`, a fingerprint of the content as stored. `noah verify <id> [receipt]` reads the note back and exits 0 when it is stored and matches, 1 when it is missing or differs. It answers "did my agent's save really land?". No new MCP tool (the six-tool cost cap is untouched); the receipt is only text in the answer. `TestAcknowledgedSavesSurviveKill` kills a writing process and checks that every receipt it printed is in the database. Not covered: a power cut or OS crash (SQLite WAL with `synchronous=NORMAL` can lose the last commits there).
- Two projects whose folders share a name (`~/work/app`, `~/play/app`) resolve to the same space. noah now records the folder each space was last used from (schema v6, table `space_roots`) and the Claude Code start-up hook adds a notice to the session context when it changes, with the fix (a `.noah` file). Moving a project reports once. Agents without the hook are not warned; the behaviour is covered by new tests.
- README (EN/ES): table of what has been checked on each system (compiles, tests run, real use), with what is not verified stated plainly.
- `noah setup` now prints the connection for Codex CLI, OpenCode, Gemini CLI, Windsurf and GitHub Copilot in VS Code, besides Claude Code and Cursor. It still never edits your configuration.

## v0.5.0 — 2026-11-26

### Added
- **Optional meaning-based search.** If a local static-embedding model (`potion-base-8M`, 30 MB, MIT) is in `~/.noah/model` or `NOAH_EMBED_MODEL`, search blends a similarity score (weight 0.3) into the ranking of notes that word search found. Pure Go reader (`internal/embed`), no cgo, no network, never downloaded by noah; off when the model is absent or `NOAH_EMBED=off`; `noah doctor` reports it. LongMemEval-S (session): hit@1 88.7% → 90.4%, hit@5 98.1% → 98.5%, preferences hit@5 86.7% → 90.0%. English-only model; Spanish untested.
- **Search by relative date.** A question such as "what did I buy two weeks ago?" or "qué compré hace dos semanas" (also yesterday, last week/month/year, ayer, el mes pasado) is turned into a date window; notes created then rank first and recency stops favouring the newest note. The date words no longer count as search terms. LongMemEval-S temporal-reasoning hit@5 went from 94.5% to 97.6%; `TestRecall` is unchanged.
- **Calendar dates in questions.** "On March 3rd", "el 3 de marzo de 2026", "2026-06-20" and "last Tuesday" / "el martes pasado" now select notes created around that day (±1 day), like relative dates. Invalid dates (31 February) and numeric 03/04/2026 are ignored. LongMemEval-S hit@1 88.3% → 88.7%; hit@5 unchanged.
- **LongMemEval-S benchmark** (`TestLongMemEval`, skipped unless `NOAH_LONGMEMEVAL` points at the dataset). noah finds the answer session in the top 5 for 98.1% of the 470 scored questions (97.0% with one memory per exchange); a random ranking scores 18.9%. Weakest category: preferences, 86.7%, where the question shares no words with the answer. Method and commands in the README and `docs/ARCHITECTURE.md`.

- Logos of Rubio (Rubio-IA) and Noah (noah), plus the shared social preview image and Roma. See `assets/BRAND.md`.

## v0.4.2

### Added
- **Easy install and upgrade.** `install.sh` (one line, macOS and Linux, verifies the checksum, never uses `sudo`, same line upgrades), a Homebrew formula (`Formula/noah.rb`) and a Scoop manifest (`bucket/noah.json`). The release workflow regenerates the formula and manifest from each release's checksums, only for the latest release. `scripts/packaging.sh` does the generating.

- **Windows one-line installer.** `install.ps1` (PowerShell, no admin rights, verifies the checksum, same line upgrades). CI installs from the latest release on macOS, Linux and Windows.

### Changed
- README (English and Spanish) opens with how noah and [Rubio-IA](https://github.com/dicapower/rubio-ia) fit together and a three-step quick start for macOS, Linux and Windows.
- The release workflow has a single trigger, runs are serialized per tag, and it checks the published files against `SHA256SUMS`. Before, creating a release started two builds that could upload mismatched files.
- `noah version` now reports the right version also when noah is built without `-ldflags` (a plain `go build` in a tagged checkout, or `go install ...@vX.Y.Z`); before it printed `dev`.
- README (English and Spanish): step-by-step upgrade (downloaded binary with checksum, source, `go install`) and a table with the flags of `save`, `search`, `context`, `stale` and `export`.

## v0.4.1

### Fixed
- **Too many `⚠` flags.** In v0.4.0 any note containing a link was flagged, which on real data meant almost every recent note about a PR or ticket, and those notes were left out of the automatic context. Links are no longer flagged, and "without asking" no longer counts as an override (it mostly appears in protective rules such as "never delete X without asking"). "always send" no longer counts either (it flagged a note saying a service should "always send" a field). Schema v4 and v5 recompute the flags of existing notes on first run.

### Changed
- README (English and Spanish) now has an upgrade section and a note on `⚠` false alarms; `docs/ARCHITECTURE.md` records the detector tuning; `CLAUDE.md` gains a rule for changing the detector.

## v0.4.0

### Added
- **Token budgets.** `mem_search` and `mem_context` take `max_tokens` (default 1,500); the session-start hook is capped by `NOAH_START_TOKENS` (default 1,500). The best hit is always returned.
- **Smarter start-up context.** Pinned notes first, then decisions, preferences and conventions (however old), and recent notes only as filler.
- **Defence against memory poisoning.** Notes containing instructions aimed at the AI, download-and-run commands, links or hidden characters are flagged (`⚠`). A flagged note written by an agent stays searchable, with a warning, but is never injected automatically. Invisible and direction-changing characters are stripped from everything shown to the agent.
- `noah stale` lists notes nobody has used for months and notes flagged as suspicious. noah now records when a memory was last handed to an agent.
- Regression tests for search quality (`TestRecall`, run in CI also at 10,000 memories) and for the token cost of the MCP tool definitions.
- `CLAUDE.md` with commands and the rules contributors must keep.

### Changed
- **Search always widens to "any term".** Before, a question whose terms all matched at least 8 notes never looked further, so the note that held the rare terms but lacked one common word of the question ("configuramos", "producción") was never a candidate. Coverage is also weighted by the rarity of each term among the candidates, whole-word matches count more than prefix matches, and the title has its own weight. On a synthetic benchmark, partial questions answered in the top 5 went from 14/20 to 20/20 at 10,000 memories (19/20 to 20/20 at 1,000); full questions stay 20/20. Cost: median search about 51 ms to 60 ms at 10,000 memories (process start included).
- Schema v3 (adds `last_used_at` and `flags`; existing notes are flagged on first run).

## v0.3.0

### Added
- **Global memory.** The reserved space `global` holds knowledge that applies to every project. Project searches, `noah context`, `mem_context` and the session-start hook include it automatically.
- `noah move <id> <space>` to promote a memory to `global` or move it between projects (CLI only: agents cannot reorganise your memories). A clash in the target space is reported, never overwritten.
- Search results name the space whenever they span more than one.

### Changed
- **Memory ids are never reused.** Deleting the newest memory used to free its number for the next one. The database migrates to schema v2 on first run; memories and the search index are kept.

### Fixed
- **Windows:** noah could not open its database because the drive letter of the path was read as a host name. CI now passes on Windows, macOS and Linux.

## v0.2.0

### Added
- `noah import engram` to bring an existing Engram database over (dry run, secrets redacted, original dates kept).
- Auto-capture hooks for Claude Code: `hook session-start` injects the save protocol and recent memories (also after compaction); `hook stop` optionally nudges the agent to save after long work.
- Relevance cutoff: weak matches are dropped instead of padding the results.
- Apache-2.0 license, English and Spanish README, CI on Linux, macOS and Windows.

## v0.1.0

- First release: Go + SQLite (FTS5) memory server over MCP stdio, project spaces, trust levels, secret redaction, topic upserts, `noah doctor`, export.

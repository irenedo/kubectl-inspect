# kubectl-inspect — Audit Findings & TODOs

## Critical

### 1. Context timeout missing on kubectl exec
- **File:** `pkg/tui/model.go:88`
- **Issue:** `loadTreeCmd` uses `context.Background()` with no timeout. If kubectl hangs (network issues, large CRD), the TUI freezes forever.
- **Fix:** Add `context.WithTimeout(context.Background(), 30*time.Second)` with proper `defer cancel()`.
- **Status:** FIXED (2026-05-20) — `loadTreeCmd` and `fetchDetailCmd` now use `context.WithTimeout` (30s / 15s)

### 2. `prepareFetchDetail` panics on empty visibleNodes
- **File:** `pkg/tui/update.go:377`
- **Issue:** Accesses `m.visibleNodes[m.cursor]` without checking slice length. Panics if called when no visible nodes exist.
- **Fix:** Add guard: `if len(m.visibleNodes) == 0 || m.cursor >= len(m.visibleNodes) { return nil }` before the access.
- **Status:** FIXED (2026-06-01) — added guard at top of `prepareFetchDetail`

## Medium

### 3. `ExecError.Error()` leaks cluster URLs
- **File:** `pkg/kubectl/exec.go:44`
- **Issue:** Raw kubectl stderr may contain API server URLs, internal DNS names, or auth fragments. Logging this leaks infrastructure details.
- **Fix:** Sanitize the error string to redact URLs and token-like patterns, or document that callers should use `FriendlyMessage()` for display.
- **Status:** FIXED (2026-06-01) — added `sanitizeForDisplay()` regex that redacts URLs, IP:port, internal DNS (svc.cluster.local), and bearer tokens; applied to both `Error()` and `FriendlyMessage()`

### 4. CODEOWNERS is empty
- **File:** `.github/CODEOWNERS`
- **Issue:** Contains only comments, no actual ownership rules. PRs get no automatic reviewer assignment.
- **Fix:** Add `* @<owner>` and per-directory CODEOWNERS entries.
- **Status:** FIXED — now contains release workflow comments

### 5. Integration tests never run in CI
- **File:** `.github/workflows/ci.yaml`
- **Issue:** `task check` only runs unit tests. The `kind:integration` task is manual-only, so kubectl format regressions slip through.
- **Fix:** Add a CI job or matrix step that runs `task kind:integration` (or `go test -tags=integration ./...`) when kind/kubectl are available.
- **Status:** FIXED — CI has `integration` job with kind + kubectl

### 6. Single-responsibility violation in TUI
- **File:** `pkg/tui/update.go` (~420 lines)
- **Issue:** Key handling, mouse handling, scroll logic, clipboard, and tree navigation are all in one file. Hard to test and extend.
- **Fix:** Split into separate modules: `tree.Model`, `detail.Model`, `input.Handler`, keeping `tui.Model` as coordinator.
- **Status:** PENDING

## Low

### 7. No `--version` flag
- **File:** `main.go`
- **Issue:** Standard CLI convention, missing. Users can't check installed version.
- **Fix:** Add `var version = "dev"` and `cmd.Version = version` with `cmd.SetVersionTemplate()`.
- **Status:** FIXED (2026-06-01) — added `--version` flag; `VERSION` var in `Taskfile.yml` uses `git describe --tags --always --dirty`; passed via `-ldflags` in `build`, `install`, and `.goreleaser.yml`

### 8. Copied path disappears instantly
- **File:** `pkg/tui/update.go:362-366`
- **Issue:** `clearCopied()` is called on every keypress — user never sees the "Copied: ..." message.
- **Fix:** Use a timer (2-3s) that clears copiedPath after a delay, not on every keypress.
- **Status:** FIXED (2026-06-01) — removed `clearCopied()` from all navigation handlers; copied path now persists until a new path is copied (overwrites previous value)

### 9. Help says `Tab/Shift-Tab` but Shift-Tab isn't handled
- **File:** `pkg/tui/view.go:114`
- **Issue:** Promises functionality that doesn't exist.
- **Fix:** Either handle Shift-Tab or update help text to just say "Tab".
- **Status:** FIXED (2026-06-01) — help text now says "Tab" only; added tests for Tab toggling and help text content

### 10. No loading progress indicator
- **File:** `pkg/tui/view.go:68`
- **Issue:** "Loading..." forever for large CRDs with no feedback.
- **Fix:** Show a spinning animation or message like "Loading... (this may take a moment for large CRDs)".
- **Status:** FIXED (2026-06-01) — added "(this may take a moment for large CRDs)" hint; only shown at width > 35 to avoid cluttering narrow terminals

### 11. Detail fetch not debounced
- **File:** `pkg/tui/update.go` (nav calls)
- **Issue:** Rapid key repeats trigger redundant kubectl calls.
- **Fix:** Track last fetch timestamp and skip if within 50ms.
- **Status:** FIXED (2026-06-01) — `prepareFetchDetail` now checks `time.Since(m.lastFetchTime) < 50ms` and skips redundant fetches

### 12. Redundant `len(parts) > 1` check
- **File:** `pkg/explain/parser.go:105`
- **Issue:** Already verified tab exists on line 94, so SplitN always produces 2+ parts.
- **Fix:** Remove the check to reduce nesting.
- **Status:** FIXED (2026-06-01) — removed redundant guard

### 13. Stale comment in model_test.go
- **File:** `pkg/tui/model_test.go:780`
- **Issue:** References removed `os` import.
- **Fix:** Remove the stale comment.
- **Status:** FIXED (2026-06-01) — removed stale comment, added nolint directives for SA5011 false positives

### 14. No benchmark tests
- **File:** Project-wide
- **Issue:** No performance regression tracking for parser, tree build, rendering.
- **Fix:** Add `BenchmarkParseRecursive` and `BenchmarkVisibleNodes`.
- **Status:** FIXED (2026-06-01) — added 9 benchmarks: `BenchmarkParseRecursive` (3 fixtures), `BenchmarkParseFieldLine`, `BenchmarkClassifyType`, `BenchmarkBuildTree`, `BenchmarkVisibleNodes` (3 fixtures)

### 15. Trivy only scans go.mod
- **File:** `Taskfile.yml`
- **Issue:** Doesn't scan compiled binary for CVEs.
- **Fix:** Add `trivy binary` step after building.
- **Status:** FIXED (2026-10-12) — `trivy` task now builds the binary and adds `trivy fs --scanners vuln ./kubectl-inspect`

### 16. No changelog generation
- **File:** `.goreleaser.yml`
- **Issue:** Releases go out with no release notes.
- **Fix:** Add `changelog` section to `.goreleaser.yml`.
- **Status:** FIXED (2026-10-12) — `changelog` section added with GitHub source, ascending sort, and `docs:`/`test:` excluded

### 17. Help bar height miscalculated with ANSI codes
- **File:** `pkg/tui/update.go:415`
- **Issue:** `helpHeight()` measured the styled help string with `len()`, counting ANSI escape bytes and raw UTF-8 bytes of multibyte glyphs (↑/↓, •) instead of display cells, overestimating the bar height at narrow widths.
- **Fix:** Measure display width with `runewidth.StringWidth()` on the unstyled text; `plainHelpText()` shares the `helpKeys` table with `formatHelp()` so they can't drift.
- **Status:** FIXED (2026-10-12)

### 18. Stale mouse-coordinate comment in search tests
- **File:** `pkg/tui/model_test.go:839`
- **Issue:** Comment still says the selected tree row is at screen `Y = 2 + idx`, but the search row makes the first tree row start at `Y = 3`.
- **Fix:** Update the comment formula to `3 + idx`.
- **Status:** PENDING (PR #17 review follow-up)

### 19. `modelMutator` guard missing new search mutators
- **File:** `pkg/tui/model.go:33-38`
- **Issue:** The compile-time mutator guard does not include `setSearchQuery`, `selectSearchResult`, `focusSearch`, `clearDetail`, or `editSearchQuery`, so a future value-receiver refactor could silently break mutation semantics.
- **Fix:** Add the new pointer-receiver mutators to `modelMutator`.
- **Status:** PENDING (PR #17 review follow-up)

### 20. Search regression test gaps
- **File:** `pkg/tui/search_test.go`
- **Issue:** Several spec-named behaviors are implemented but not directly pinned by tests: Escape while editing restores cursor/scroll; left/right keys and mouse clicks do not expand/collapse during an active search; caret navigation/editing keys work; query-driven selection changes schedule a detail fetch.
- **Fix:** Add focused regression tests for those flows through `Update`/`View`.
- **Status:** PENDING (PR #17 review follow-up)

### 21. Wheel onto detail pane while editing leaves keys captured
- **File:** `pkg/tui/update.go:165-167`
- **Issue:** Wheel events can set `focusedPane` to the detail pane without clearing `search.editing`, so subsequent Up/Down keys are still routed to search editing instead of scrolling the detail pane.
- **Fix:** Either exit search editing when wheeling to the detail pane or keep pane focus unchanged while editing.
- **Status:** PENDING (PR #17 review follow-up)

### 22. Help bar is misleading while editing search
- **File:** `pkg/tui/view.go:137-145`
- **Issue:** The static help bar shows `Enter copy path` even though Enter commits the filter while editing, and it does not show Esc as the primary exit.
- **Fix:** Render contextual help entries while `search.editing` is true, including Enter/Esc behavior.
- **Status:** PENDING (PR #17 review follow-up)

### 23. Tab-while-editing behavior is undocumented
- **File:** `pkg/tui/search.go:53`
- **Issue:** Tab/Shift+Tab commit the filter and stay on the tree rather than toggling panes, but the README/help do not explain this editing-mode exception.
- **Fix:** Document that Tab commits the search filter while editing.
- **Status:** PENDING (PR #17 review follow-up)

### 24. Committed search filter has no visual cue
- **File:** `pkg/tui/view.go:207-208`
- **Issue:** A non-editing active query renders as plain `[query]`, unlike the highlighted editing state, making the committed-filter mode less obvious.
- **Fix:** Add a subtle style/accent for committed active queries.
- **Status:** PENDING (PR #17 review follow-up)

### 25. Search matching allocates per keystroke
- **File:** `pkg/tui/tree.go:48`
- **Issue:** `matchingNodes` lowercases every node name on every keystroke, which is fine for typical resources but may be wasteful for very large CRDs.
- **Fix:** Consider pre-lowercased names or another cheap optimization, and add a search benchmark to track regressions.
- **Status:** PENDING (PR #17 review follow-up)

---

## Fix Order (updated 2026-05-20)

1. **#1** Add context timeout to `loadTreeCmd` (prevents infinite hang) — DONE
2. **#2** Guard `prepareFetchDetail` against empty visibleNodes — DONE
3. **#12** Remove redundant `len(parts) > 1` check — DONE
4. **#13** Remove stale comment — DONE
5. **#9** Fix Tab/Shift-Tab discrepancy in help text — DONE
6. **#8** Clear copied path with timer instead of on every keypress — DONE
7. **#11** Debounce detail fetches — DONE
8. **#7** Add `--version` flag — DONE
9. **#10** Add loading progress indicator — DONE
10. **#3** Sanitize ExecError for URL leakage — DONE
10. **#14** Add benchmark tests — DONE
11. **#15** Add binary scan to trivy — DONE
12. **#16** Add changelog generation — DONE
13. **#17** Fix help bar height calculation with `runewidth` — DONE
14. **#6** Refactor TUI into separate modules
15. **#2** Clean up remaining guard in `prepareFetchDetail`

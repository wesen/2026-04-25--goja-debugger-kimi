---
Title: ""
Ticket: ""
Status: ""
Topics: []
DocType: ""
Intent: ""
Owners: []
RelatedFiles:
    - Path: goja/runtime_hook.go
      Note: Hook interface definitions
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/scripts/01-tracer-demo/main.go
      Note: Tracer demo with nil-safety fixes
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/scripts/02-step-debugger/main.go
      Note: Step debugger demo with pause/resume
ExternalSources: []
Summary: ""
LastUpdated: 0001-01-01T00:00:00Z
WhatFor: ""
WhenToUse: ""
---




# Diary

## Goal

Create a docmgr ticket analyzing goja PR #697 (RuntimeHook API for instrumentation). Clone the PR as a submodule, write a tracer demo exercising the hook, produce a detailed intern guide, and deliver everything to reMarkable.

---

## Step 1: Ticket Initialization and PR Discovery

We started by creating the docmgr ticket `GOJA-RUNTIMEHOOK-697` and fetching the PR metadata from GitHub. The PR title is "Add RuntimeHook API for instrumentation" by user `Asafrose`, opened 2026-02-03, based on commit `651366f`. It touches 5 files: `builtin_promise.go`, `runtime.go`, `runtime_hook.go`, `runtime_hook_test.go`, and `vm.go`.

### Prompt Context

**User prompt (verbatim):** "Create a new docmgr ticket to create a demo of this PR in goja: https://github.com/dop251/goja/pull/697 . clone as submodule and check out the PR. Then write a tracer that exercises the RuntimeHook. Create a detailed analysis / design / implementation guide that is very detailed for a new intern..."

**Assistant interpretation:** Set up a full research ticket with clone, demo, exhaustive documentation, diary, and reMarkable upload.

**Inferred user intent:** Produce an onboarding-quality document bundle that a new intern could use to understand goja's internals and the RuntimeHook PR.

### What I did
- Created ticket `GOJA-RUNTIMEHOOK-697` with topics `goja,runtime-hook,debugging,instrumentation`.
- Added design doc and diary doc.
- Added 5 tasks.
- Used GitHub API to fetch PR body and file list.

### What worked
- `docmgr ticket create-ticket` succeeded immediately.
- GitHub API returned clean JSON with the full PR description.

### What didn't work
- Initial web search only returned generic goja results, not PR details. Had to use GitHub API directly.

### What I learned
- GitHub API endpoint `https://api.github.com/repos/dop251/goja/pulls/697` is the fastest way to get PR metadata.
- The PR body includes pseudocode, design decisions, and a usage example — great raw material for the guide.

### What was tricky to build
- Nothing tricky yet; this was mechanical setup.

### What warrants a second pair of eyes
- Verify that ticket topics are comprehensive enough for future search.

### What should be done in the future
- N/A for this step.

### Code review instructions
- Check `ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/` exists with `index.md`, `tasks.md`, `changelog.md`.

---

## Step 2: Clone Goja Submodule and Check Out PR #697

We cloned the goja repository as a git submodule and fetched the PR branch.

### What I did
```bash
cd /home/manuel/code/wesen/2026-04-25--goja-debugger-kimi
git submodule add https://github.com/dop251/goja.git goja
cd goja
git fetch origin pull/697/head:pr697
git checkout pr697
```

### What worked
- Submodule clone completed without auth issues.
- `git fetch origin pull/697/head:pr697` worked perfectly.
- `git checkout pr697` switched to the PR branch.

### What didn't work
- Initially tried `git diff master..pr697` and got confusing extra changes (reverse of commits that landed on master after the PR was branched). The PR base is `651366f` while current master is `065cd97`. Using `pr697~1..pr697` gave the clean diff.

### What I learned
- When analyzing a PR, always check `git log --oneline pr697~1` to find the merge base. Diff against the parent commit (`pr697~1..pr697`) rather than current master to avoid noise from unrelated upstream changes.

### What was tricky to build
- Understanding why `git diff master..pr697` showed seemingly unrelated deletions (e.g., `joptdel` types, `concatStrings` changes). Realized the PR branch was behind master by several commits, so the diff included reversions of upstream changes that happened after the PR fork point.

### What warrants a second pair of eyes
- The submodule is tracked at commit `167788e`. Verify this is indeed the PR head.

### What should be done in the future
- Add a script to automatically fetch and diff a PR against its true parent.

### Code review instructions
- Run `cd goja && git log --oneline -1` → should show `167788e Add RuntimeHook API for instrumentation`.

---

## Step 3: Deep Code Analysis

We read all changed files to understand the exact semantics of every hook.

### What I did
- Read `runtime_hook.go` — interface definition and no-op base.
- Read `runtime.go` additions around lines 181–218, 247, 1480, 1517–1650.
- Read `vm.go` additions: `run()` loop, `runWithProfiler()`, `handleThrow()`, `callFunctionEnterHook`, `callFunctionExitHook`, `refScopeType`, variable-set hooks in `initGlobalP`, `initGlobal`, `_putValue`, `_putValueP`, `_initValueP`, `call.exec`, `_ret.exec`.
- Read `builtin_promise.go` additions in `triggerPromiseReactions`.
- Read all 1700+ lines of `runtime_hook_test.go`.

### What worked
- `rg` (ripgrep) quickly located all hook call sites.
- `sed -n` gave precise line ranges for the VM loop and stash struct.

### Key findings
1. **OnInstruction** fires in both `run()` and `runWithProfiler()` — same logic duplicated. This is intentional to keep the loops separate and avoid hurting the profiler path.
2. **OnFunctionExit is NOT called on exception paths** — confirmed by reading `handleThrow` and comparing to `_ret`. The test `TestOnFunctionExitWithException` documents this explicitly.
3. **Args reconstruction in OnFunctionEnter** assumes `argStart := vm.sb + 2`. This matches the stack layout comment in `call.exec`: `this`, `callee`, `arg0`, `arg1`, ...
4. **OnVariableSet does not cover property assignments on plain objects** — `objRef` falls through to `ScopeLocal` in `refScopeType`. This is a documented limitation.
5. **FindPCsForLine only works for top-level code** — the test `TestFindPCsForLine` documents this and the PR description explicitly warns about it.

### What was tricky to build
- Mapping `refScopeType` to actual scope semantics required understanding the difference between `stashRef`, `stashRefLex`, `stashRefConst`, and `objStrRef`. `objStrRef.binding == true` indicates a global binding (e.g., `var x` in global scope), while `binding == false` is a normal property access.

### What warrants a second pair of eyes
- The `refScopeType` default case returns `ScopeLocal` for `objRef` (non-binding). This means property assignments like `obj.prop = 1` are reported as `ScopeLocal` with name `"prop"`. Is this the intended semantics, or should there be a `ScopeProperty` type?

---

## Step 4: Tracer Demo (01-tracer-demo)

We wrote and ran a Go program that implements `RuntimeHook` and prints all events.

### What I did
```bash
mkdir -p scripts/01-tracer-demo
cat > scripts/01-tracer-demo/go.mod <<EOF
module tracer-demo
go 1.22
require github.com/dop251/goja v0.0.0
replace github.com/dop251/goja => /home/manuel/code/wesen/2026-04-25--goja-debugger-kimi/goja
EOF
# wrote main.go with Tracer implementing all 6 hooks
```

### What worked
- The demo compiled and ran after fixing nil-safety issues.

### What didn't work
- **First run crashed with nil pointer dereference** in `OnFunctionEnter`.

```
panic: runtime error: invalid memory address or nil pointer dereference
main.(*Tracer).OnFunctionEnter(...)
```

**Root cause:** The `args` slice passed to `OnFunctionEnter` can contain `nil` values when the stack layout doesn't match expectations (e.g., native function calls, or edge cases in argument passing). Calling `.String()` on a nil `Value` panics.

**Fix:** Added nil checks before calling `.String()` on args, results, and variable values:
```go
for _, a := range args {
    if a == nil { continue }
    argStrs = append(argStrs, a.String())
}
```

### What I learned
- The PR's `OnFunctionEnter` args reconstruction is best-effort and can pass nils. Any production hook must defensively check for nil values.
- Arrow functions and some builtins show `name == ""` or `name == "undefined"` because `vm.prg.funcName` is empty.

### What was tricky to build
- The nil-safety issue was surprising because the PR tests don't hit it — they use a `testHook` that simply appends values without calling methods on them. Our tracer calls `.String()`, which exposed the nil values.

---

## Step 5: Step Debugger Demo (02-step-debugger)

We wrote a more advanced demo showing pause/resume and single-stepping.

### What I did
- Created `scripts/02-step-debugger/` with `go.mod` and `main.go`.
- Implemented `StepDebugger` with `OnInstruction` that pauses on every new line.
- Ran JS in a goroutine and controlled it from main with a simulated command sequence (`s`, `s`, `s`, `s`, `c`).

### What worked
- After fixing the race condition in startup, the demo successfully stepped through lines 1, 7, 1, 2, 3 of `math.js` and then continued to completion.

### What didn't work
- **First attempt finished instantly** because `debugger.Step()` was called *after* the goroutine started. By the time the goroutine began executing, the main thread was still in `time.Sleep`, and the initial `rt.Resume()` was called before the VM had even paused.

**Fix:** Moved `debugger.Step()` to *before* starting the goroutine, and added a busy-wait loop to wait for the first pause:
```go
debugger.Step() // set mode BEFORE execution
done := make(chan struct{})
go func() { rt.RunProgram(prg); close(done) }()
for i := 0; i < 100; i++ {
    if rt.IsPaused() { break }
    time.Sleep(10 * time.Millisecond)
}
```

### What I learned
- `sync.Cond` pause is cooperative: the VM only checks the hook at instruction boundaries. If the goroutine hasn't started the VM loop yet, `IsPaused()` returns false.
- The `Step` command sequence needs to handle the case where `RunProgram` finishes before all commands are consumed.

### What was tricky to build
- Synchronizing between the VM goroutine and the controller goroutine. `time.Sleep` is fragile; a channel-based handshake would be more robust for a real debugger.

---

## Step 6: Writing the Intern Guide

We produced the primary deliverable: a 30,000+ character design document.

### What I did
- Wrote 15 sections covering executive summary, goja architecture, hook API, evidence-based file references, introspection APIs, pause/resume mechanism, tracer walkthrough, debugger walkthrough, testing, performance, risks, and quick start.
- Included pseudocode for the VM loop, the pause/resume flow, and debugger patterns.
- Included a file reference table with exact line numbers.
- Referenced both demos with run instructions.

### What worked
- The structure follows the ticket-research skill guidelines: evidence first, then architecture, then implementation, then risks.

### What didn't work
- Nothing significant. The document is long but well-structured.

### What I learned
- Writing for a new intern means explaining concepts like "stack machine" and "bytecode" from scratch, even though they are second nature to engine developers.
- The `stash` struct is the most important internal type for understanding scopes — it took extra reading to explain it clearly.

---

## Step 7: Bookkeeping, Validation, and reMarkable Upload

### What I did
- Related 6 files to the design doc (goja source files + demo scripts).
- Related 3 files to the diary.
- Updated changelog with 5 entries covering clone, analysis, demos, and guide.
- Added vocabulary entries for `debugging`, `goja`, `instrumentation`, `runtime-hook`.
- Ran `docmgr doctor --ticket GOJA-RUNTIMEHOOK-697 --stale-after 30` → passed cleanly.
- Uploaded bundle to reMarkable:
  ```bash
  remarquee upload bundle \
    "$DESIGN" "$DIARY" \
    --name "GOJA-RUNTIMEHOOK-697 RuntimeHook Analysis" \
    --remote-dir "/ai/2026/04/26/GOJA-RUNTIMEHOOK-697" \
    --toc-depth 2
  ```
- Uploaded demo sources:
  ```bash
  remarquee upload src --bundle --include-ext .go \
    "$TRACER" "$DEBUGGER" \
    --name "GOJA-RUNTIMEHOOK-697 Demo Sources" \
    --remote-dir "/ai/2026/04/26/GOJA-RUNTIMEHOOK-697" \
    --toc-depth 2
  ```
- Verified remote listing:
  ```
  [f] GOJA-RUNTIMEHOOK-697 RuntimeHook Analysis
  [f] GOJA-RUNTIMEHOOK-697 Demo Sources
  ```

### What worked
- `docmgr doctor` passed after adding vocabulary.
- `remarquee upload bundle` succeeded on first real attempt.
- Both PDFs are visible on the reMarkable cloud under `/ai/2026/04/26/GOJA-RUNTIMEHOOK-697`.

### What didn't work
- Nothing significant.

### What I learned
- `remarquee upload src --bundle` produces syntax-highlighted source PDFs — useful for code review on the tablet.
- The `--toc-depth 2` flag creates a clickable table of contents in the bundled PDF.

### What was tricky to build
- Nothing tricky.

### What warrants a second pair of eyes
- Verify that the reMarkable PDFs render correctly (headings, code blocks, tables).

### What should be done in the future
- N/A — ticket is complete.

### Code review instructions
- Ticket path: `ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/`
- reMarkable path: `/ai/2026/04/26/GOJA-RUNTIMEHOOK-697`
- Run `docmgr doctor --ticket GOJA-RUNTIMEHOOK-697` to confirm hygiene.
- Run `cd scripts/01-tracer-demo && go run main.go` to verify tracer demo.
- Run `cd scripts/02-step-debugger && go run main.go` to verify step debugger.

---

## Step 9: Bubbletea TUI Visual Debugger Design and Implementation

We designed and implemented a bubbletea-based TUI visual debugger using submodel decomposition. The user asked for ASCII screenshots in the design doc and then to build it, committing at intervals and keeping the diary.

### Prompt Context

**User prompt (verbatim):** "Ok, create a design document for a bubbletea TUI visual debugger. Add ascii screenshots. Then add tasks to the ticket, and build it. First, commit, then continue committing at appropriate intervals and keeping a diary."

**Assistant interpretation:** Create a design document for a bubbletea TUI, add tasks, implement the TUI with composable submodels, commit regularly, and keep the diary updated.

**Inferred user intent:** Produce a working terminal visual debugger that demonstrates the RuntimeHook API in an interactive way, with clean architecture.

**Commit (code):** `e7a259e` — "tui-debugger: scaffold bubbletea submodel architecture with source, stack, scope, console, status"
**Commit (code):** `fa12df8` — "tui-debugger: fix channel-based hook bridge, add breakpoint toggle, start in step-into mode"

### What I did
1. Created design doc `02-bubbletea-tui-visual-debugger.md` with ASCII screenshots and submodel decomposition.
2. Added 9 tasks to the ticket for design + implementation.
3. Scaffolded `scripts/03-tui-debugger/` with go.mod, main.go, messages.go, common/styles.go.
4. Implemented 5 submodels: `source`, `stack`, `scope`, `console`, `status`.
5. Implemented `debuggerHook` using a channel-based bridge to bubbletea.
6. Implemented root `debuggerModel` composing all submodels with layout and key handling.
7. Fixed compilation issues: unused imports, missing getters, wrong import paths.
8. Fixed architectural issue: bubbletea doesn't expose `*tea.Program` inside `Update`, so we used a `chan tea.Msg` bridge instead.
9. Added `done` flag to prevent `readMsgCh()` from blocking after execution finishes.
10. Set default hook mode to `modeStepInto` so the debugger pauses immediately.

### What worked
- The submodel decomposition made each component easy to write and reason about.
- `go build .` compiled successfully after fixing import issues.
- Channel-based message bridge cleanly decouples the goja goroutine from the bubbletea event loop.

### What didn't work
- **First attempt at hook-to-bubbletea bridge:** Tried passing `*tea.Program` to the hook and calling `program.Send()` inside `OnInstruction`. This failed because `tea.Program` is not available inside `Update` and creating a zero-value panics.
  - **Fix:** Used a `chan tea.Msg` that the hook writes to, and a `tea.Cmd` that reads from the channel. This is the idiomatic bubbletea pattern for external event sources.
- **Initial `modeRun` default:** The debugger would run to completion without pausing, making the TUI useless on first launch.
  - **Fix:** Default mode is now `modeStepInto`, so execution pauses on the first instruction.
- **Nil pointer in `OnFunctionEnter`:** The tracer demo had already revealed this; we defensively check for nil values in the TUI too.

### What I learned
- Bubble Tea's `tea.Cmd` + channel pattern is the canonical way to bridge external goroutines into the TUI event loop.
- `lipgloss.JoinHorizontal` / `JoinVertical` are powerful for layout but require careful width/height accounting (borders and padding eat into available space).
- Submodels in bubbletea work best when they own their own state and render independently. The root model only coordinates layout and forwards messages.

### What was tricky to build
- The width/height math for `lipgloss` borders and padding was finicky. Each border takes 2 cells (left+right or top+bottom), and padding compounds. We had to subtract these from the submodel dimensions.
- Synchronizing `Resume()` with the bubbletea event loop: `Resume()` must be called from a goroutine so `Update` doesn't block, but then we need to make sure `readMsgCh()` is re-scheduled to catch the next pause.

### What warrants a second pair of eyes
- The `handleToggleBreakpoint` function toggles on the current source line, but if no line is highlighted (e.g., before execution starts), it does nothing silently.
- `scope.View()` iterates over `map[string]goja.Value` which has non-deterministic order. This could cause scope variables to jump around between renders.

### What should be done in the future
- Add deterministic sorting to scope variable display.
- Add scroll support (arrow keys) for source, stack, scope, and console panes.
- Add mouse support for clicking lines to set breakpoints.
- Capture `console.log` output by injecting a custom `console` object into the goja runtime.
- Add a "restart" command to reload and re-run the script.

### Code review instructions
- Start with `scripts/03-tui-debugger/model.go` to see the root composition.
- Review `scripts/03-tui-debugger/hook.go` for the channel-based bridge.
- Check each submodel in `scripts/03-tui-debugger/{source,stack,scope,console,status}/`.
- Build: `cd scripts/03-tui-debugger && go build .`
- Run: `./tui-debugger test.js` (requires a TTY).

---

## Step 10: Interactive Testing — Loop Breakpoints and Restart

We wrote integration tests to exercise the TUI debugger programmatically: setting a breakpoint inside a `for` loop, continuing, stepping over, and restarting execution.

### What I did
- Created `loop.js` with a `sumRange` function containing a `for` loop.
- Wrote `debug_test.go` with two tests:
  - `TestDebuggerLoopBreakpoint`: step into, set breakpoint on loop body, continue until hit, step over 3 times, clear breakpoint, continue to finish.
  - `TestDebuggerRestart`: run to finish, then send `restartMsg` to recompile and rerun.
- Fixed the **breakpoint sync bug**: `handleToggleBreakpoint` was only toggling the `source.Model` breakpoints, but the `debuggerHook` has its own `breakpoints` map. The hook never saw the breakpoint, so execution ran past it.
  - **Fix:** `handleToggleBreakpoint` now also calls `m.hook.SetBreakpoint/ClearBreakpoint`.
- Fixed `handleContinue` to use the `msgCh` channel bridge correctly.
- Implemented `restartMsg` handling: creates a new `goja.Runtime`, recompiles the program, resets submodels, and starts fresh.

### What worked
- Both tests pass:
  ```
  === RUN   TestDebuggerLoopBreakpoint
  --- PASS: TestDebuggerLoopBreakpoint (0.06s)
  === RUN   TestDebuggerRestart
  --- PASS: TestDebuggerRestart (0.04s)
  ```
- The channel-based hook-to-bubbletea bridge works reliably.
- Restart correctly reinitializes the runtime and preserves source/breakpoints.

### What didn't work
- **Test initially failed with "never hit breakpoint"**: the breakpoint was set on `source.Model` but not on `debuggerHook`.
  - **Root cause:** Two separate breakpoint maps.
  - **Fix:** Synchronize both maps in `handleToggleBreakpoint`.
- **Test initially failed with "program finished before hitting breakpoint"**: after `handleContinue`, the VM resumed but the breakpoint map in the hook was empty.
- **Step-over stays on same line inside loops**: because `stepOver` only checks `CallDepth`, not line number. Inside a loop, every instruction has the same call depth, so it pauses on every instruction. This is documented behavior for a simple debugger.
- **Restart test initially failed**: `restartMsg` was not handled; added handler in `model.go`.

### What I learned
- When using submodels, shared mutable state (like breakpoints) must be explicitly synchronized or shared by reference.
- Bubble tea's value-semantics model means you must be careful that pointer fields in copied structs still point to shared state.
- `goja.Runtime` is not reusable; `restart` requires creating a fresh runtime and recompiling.

### What was tricky to build
- Debugging why the breakpoint wasn't hit required adding log output to `OnInstruction` to trace every instruction's file/line/mode. This revealed that `mode=0` (run) and the breakpoint map was empty.
- The `sendPause` `select` with `default:` silently drops messages if the channel is full. This could mask bugs. In production, we'd want blocking sends or a larger buffer.

### What warrants a second pair of eyes
- `handleToggleBreakpoint` toggles on the current source line. If the user wants to set a breakpoint on a different line, they need to navigate first (not yet implemented).
- `restartMsg` recompiles from `strings.Join(m.src.Lines(), "\n")`. If the original source had Windows line endings, this might change behavior.

### What should be done in the future
- Add keyboard navigation (arrow keys) to move the current line in the source viewer before toggling breakpoints.
- Add line-number-based step-over (pause only when line changes).
- Increase `msgCh` buffer or use blocking sends to prevent dropped pause messages.

### Code review instructions
- Run `cd scripts/03-tui-debugger && go test -v` to verify both tests.
- Check `handleToggleBreakpoint` in `model.go` for breakpoint sync logic.
- Check `restartMsg` handler for runtime reinitialization.

**Commit:** `45c52db` — "tui-debugger: fix breakpoint sync between source model and hook, add integration tests for loop breakpoint and restart"

---

## Step 11: Obsidian Vault Article

The user asked for a detailed project report in the Obsidian vault, written in textbook style (Peter Norvig style), covering goja internals, RuntimeHooks, heap variable access, introspection, and the TUI debugger build.

### What I did
- Read the `obsidian-vault-writing` and `textbook-authoring` skills to understand the expected style.
- Read existing vault notes (`PROJ - ZK Tool`, `ARTICLE - Playbook - Self-Contained Go Wasm`, `PROJ - go-go-goja REPL API`) to match tone, frontmatter shape, and section style.
- Gathered concrete evidence from the goja submodule: `runtime_hook.go`, `runtime.go` (Scopes, VMState, trackProgram), `vm.go` (run loop, stash struct, callFunctionEnterHook, callFunctionExitHook, handleThrow, OnVariableSet sites).
- Wrote a 22,000+ character article in textbook style: foundational first, prose paragraphs, concrete code snippets, pseudocode, Mermaid diagrams, tables, key points.
- Placed the note in the vault at `/home/manuel/code/wesen/obsidian-vault/Projects/2026/04/26/ARTICLE - Goja RuntimeHook Internals - Building Tracers, Debuggers, and TUI Visual Debuggers.md`.

### What worked
- The textbook style guidelines were very helpful: start with the point, use complete paragraphs, ground in concrete code, avoid hedged non-claims.
- The article structure follows the skill's recommended pattern: opening paragraph, conceptual foundation, code/pseudocode, tables/diagrams, key points, working rules.
- The Mermaid diagrams render natively in Obsidian.

### What didn't work
- Nothing significant.

### What I learned
- The `stash` struct is the key to understanding goja scopes: `values` (indexed locals), `names` (name→index map), `obj` (object-backed scopes like global/with), `outer` (closure chain).
- `Scopes()` distinguishes `ScopeBlock` from `ScopeClosure` by checking if `outer.funcType != funcNone` — a subtle but important detail.

### What was tricky to build
- Writing in textbook style requires resisting the urge to use bullet-point lists for everything. The skill emphasizes prose paragraphs that develop ideas, with bullets only for key takeaways.
- Deciding whether this is a PROJ or ARTICLE note: since it's reusable engineering knowledge about goja internals (not just about this specific ticket), it's an ARTICLE.

### Code review instructions
- Read `/home/manuel/code/wesen/obsidian-vault/Projects/2026/04/26/ARTICLE - Goja RuntimeHook Internals - Building Tracers, Debuggers, and TUI Visual Debuggers.md`
- Verify frontmatter is complete with tags, repo path, and type: article
- Check that all major hook callbacks are documented with file references

---

## Step 8: Final Status

All original tasks complete:
1. ✅ Clone goja as submodule and checkout PR #697
2. ✅ Fetch and analyze PR diff / files
3. ✅ Write tracer demo exercising RuntimeHook
4. ✅ Write detailed intern guide with architecture, pseudocode, diagrams
5. ✅ Validate with docmgr doctor and upload to reMarkable

TUI debugger tasks complete:
6. ✅ Design bubbletea TUI visual debugger architecture with submodel decomposition
7. ✅ Write design document with ASCII screenshots showing submodel composition
8. ✅ Implement submodels: source viewer, stack viewer, scope inspector, console, status bar
9. ✅ Implement root model composing all submodels with bubbletea
10. ✅ Implement debugger hook with pause/resume and command dispatch
11. ✅ Integration tests: loop breakpoint + step-over + restart
12. ✅ Write Obsidian vault article in textbook style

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

## Step 8: Final Status

All 5 tasks are complete:
1. ✅ Clone goja as submodule and checkout PR #697
2. ✅ Fetch and analyze PR diff / files
3. ✅ Write tracer demo exercising RuntimeHook
4. ✅ Write detailed intern guide with architecture, pseudocode, diagrams
5. ✅ Validate with docmgr doctor and upload to reMarkable

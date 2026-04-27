---
Title: ""
Ticket: ""
Status: ""
Topics: []
DocType: ""
Intent: ""
Owners: []
RelatedFiles:
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/design-doc/02-bubbletea-tui-visual-debugger.md
      Note: Bubbletea TUI debugger design with submodel decomposition
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/scripts/03-tui-debugger/hook.go
      Note: RuntimeHook bridge using channel to send pauseMsg
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/scripts/03-tui-debugger/model.go
      Note: Root debugger model composing submodels
ExternalSources: []
Summary: ""
LastUpdated: 0001-01-01T00:00:00Z
WhatFor: ""
WhenToUse: ""
---




# Bubbletea TUI Visual Debugger — Submodel Architecture

## 1. Executive Summary

This document designs a **terminal UI visual debugger** for goja, built with
[Bubble Tea](https://github.com/charmbracelet/bubbletea) (the Go TUI framework
from Charm).  The debugger attaches a `RuntimeHook` to a goja `Runtime` and
lets the user step through JavaScript execution, inspect variables, view the
call stack, set breakpoints, and see console output — all inside the terminal.

The key architectural decision is **submodel decomposition**: instead of one
monolithic `model`, we split the UI into small, focused `tea.Model`s that are
easier to build, test, and reason about.  A root `DebuggerModel` composes them,
forwards messages, and synchronises shared state (current pause context).

---

## 2. Why Submodels?

Bubble Tea’s `Update(msg tea.Msg) (tea.Model, tea.Cmd)` pattern naturally
supports composition: a parent model can hold child models, call their
`Update()` methods, and stitch their `View()` strings together with
[`lipgloss`](https://github.com/charmbracelet/lipgloss).

**Benefits of decomposition:**

| Concern | Monolith pain | Submodel relief |
|---------|---------------|-----------------|
| Source viewer | Scroll logic + breakpoint rendering + cursor logic all mixed | `SourceModel` owns only source-code pane logic |
| Variable inspector | Tree expansion + value formatting + scroll in one file | `ScopeModel` owns scope-tree logic |
| Call stack | Stack frame rendering mixed with execution control | `StackModel` owns stack pane |
| Console output | Log buffering + scrollback + ANSI parsing mixed | `ConsoleModel` owns log pane |
| Testing | Hard to unit-test a 500-line `Update` switch | Each submodel is independently testable |
| Reuse | Can’t reuse the source viewer elsewhere | `SourceModel` is a reusable component |

**Composition rule:**
> Each submodel receives **all** messages but only acts on the ones it cares
> about.  The root model forwards `tea.KeyMsg` and custom `pauseMsg` alike.

---

## 3. Full ASCII Screenshot — Debugger Layout

```
┌──────────────────────────────────────────┬──────────────────────────────┐
│  Source: demo.js                         │  Call Stack                  │
│  1  ▸function fib(n) {                   │  ▸0 fib(n=5)    demo.js:1   │
│  2      if (n <= 1) return 1;            │   1 <anonymous>  demo.js:10 │
│  3  ●    return fib(n-1) + fib(n-2);     │                              │
│  4      return 1;                        │  Scopes                      │
│  5  }                                    │  ▾ Local (fib)               │
│  6                                       │    n  = 5  (number)          │
│  7  var r = fib(5);                      │  ▾ Global                    │
│  8  console.log(r);                      │    r  = undefined            │
│                                          │                              │
│  ▸ = current PC    ● = breakpoint        │                              │
│                                          │                              │
├──────────────────────────────────────────┴──────────────────────────────┤
│  Console                                                                │
│  > fib(5) called                                                        │
│  > OnInstruction pc=12  demo.js:3                                       │
│  > fib(4) called                                                        │
│                                                                         │
├─────────────────────────────────────────────────────────────────────────┤
│  [F5]Continue  [F10]StepOver  [F11]StepInto  [F9]ToggleBP  [Q]uit     │
│  Status: PAUSED  pc=12  line=3  func=fib                                │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## 4. Submodel Inventory

### 4.1 SourceModel — source-code pane

**Responsibilities:**
- Render source file with line numbers.
- Highlight the **current line** (`▸`).
- Show **breakpoints** (`●`).
- Support vertical scrolling if source is taller than pane.
- Accept `SetSource(name, lines)` and `SetCurrentLine(n)` commands.

**State:**
```go
type SourceModel struct {
    filename    string
    lines       []string          // source split by newline
    breakpoints map[int]bool      // 1-based line numbers
    currentLine int               // 1-based, 0 = none
    offset      int               // scroll offset (0-based)
    width       int
    height      int
}
```

**Messages it handles:**
- `tea.WindowSizeMsg` — recompute `width`, `height`.
- `setSourceMsg{file, lines}` — load new source.
- `setCurrentLineMsg{line}` — move the execution arrow.
- `toggleBreakpointMsg{line}` — flip a breakpoint.

**View excerpt (ASCII):**
```
  1  ▸function fib(n) {
  2      if (n <= 1) return 1;
  3  ●    return fib(n-1) + fib(n-2);
  4      return 1;
  5  }
```

### 4.2 StackModel — call-stack pane

**Responsibilities:**
- Render the JS call stack top-to-bottom (most recent first).
- Show function name, arguments, file, and line for each frame.
- Highlight the selected frame.

**State:**
```go
type StackFrameInfo struct {
    FuncName string
    Args     []string
    File     string
    Line     int
    PC       int
}

type StackModel struct {
    frames []StackFrameInfo
    cursor int   // selected frame
    width  int
    height int
}
```

**View excerpt (ASCII):**
```
▸0 fib(n=5)    demo.js:1
 1 <anonymous>  demo.js:10
```

### 4.3 ScopeModel — variable inspector pane

**Responsibilities:**
- Render scope chain (local → closure → global).
- Show variable names, values, and types.
- Allow collapsing / expanding scopes (optional v1: all expanded).
- Re-render when the selected stack frame changes.

**State:**
```go
type ScopeInfo struct {
    Type      goja.ScopeType
    Name      string
    Variables map[string]goja.Value
}

type ScopeModel struct {
    scopes []ScopeInfo
    width  int
    height int
}
```

**View excerpt (ASCII):**
```
▾ Local (fib)
  n  = 5  (number)
▾ Global
  r  = undefined
```

### 4.4 ConsoleModel — log / output pane

**Responsibilities:**
- Append timestamped debugger events and JS `console.log` output.
- Auto-scroll to bottom.
- Support manual scrollback.

**State:**
```go
type LogEntry struct {
    Time time.Time
    Tag  string   // "DBG", "JS", "ERR"
    Text string
}

type ConsoleModel struct {
    entries []LogEntry
    offset  int   // scrollback offset
    width   int
    height  int
}
```

**View excerpt (ASCII):**
```
> fib(5) called
> OnInstruction pc=12  demo.js:3
> fib(4) called
```

### 4.5 StatusBarModel — status line

**Responsibilities:**
- Show current execution state (`RUNNING`, `PAUSED`, `FINISHED`).
- Show key bindings hint.
- Show current PC / line / function.

**State:**
```go
type StatusBarModel struct {
    state      string   // "RUNNING" | "PAUSED" | "FINISHED"
    pc         int
    line       int
    funcName   string
    fileName   string
    width      int
}
```

**View excerpt (ASCII):**
```
[F5]Continue  [F10]StepOver  [F11]StepInto  [F9]ToggleBP  [Q]uit
Status: PAUSED  pc=12  line=3  func=fib
```

---

## 5. Root Model — DebuggerModel

The root model owns the submodels and the goja `Runtime`.  It is the only place
that talks to the hook.

### 5.1 State

```go
type DebuggerModel struct {
    // Submodels
    source SourceModel
    stack  StackModel
    scope  ScopeModel
    console ConsoleModel
    status StatusBarModel

    // Goja runtime + hook
    rt       *goja.Runtime
    hook     *debuggerHook
    program  *goja.Program

    // Execution control
    mode       debugMode   // stepInto | stepOver | run
    stepDepth  int         // call depth for step-over
    done       chan struct{}
}

type debugMode int

const (
    modeRun debugMode = iota
    modeStepInto
    modeStepOver
)
```

### 5.2 Message flow diagram

```
User presses F10 (StepOver)
         │
         ▼
  tea.KeyMsg{Type: tea.KeyF10}
         │
         ▼
  DebuggerModel.Update(msg)
         │
         ├──► StatusBarModel.Update(msg)  ──► re-render hints
         │
         └──► hook.mode = modeStepOver
              hook.stepDepth = len(rt.CaptureCallStack(0,nil))
              rt.Resume()
                   │
                   ▼
              VM goroutine wakes from sync.Cond.Wait()
              runs one instruction loop
              OnInstruction fires again
                   │
                   ▼
              hook decides: "stepOver done?"
                   │ yes
                   ▼
              hook returns HookResultPause
              sends pauseMsg over tea.Program channel
                   │
                   ▼
              DebuggerModel.Update(pauseMsg)
                   │
                   ├──► SourceModel.Update(setCurrentLineMsg{line})
                   ├──► StackModel.Update(stackSnapshotMsg{frames})
                   ├──► ScopeModel.Update(scopeSnapshotMsg{scopes})
                   ├──► ConsoleModel.Update(logMsg{"paused at ..."})
                   └──► StatusBarModel.Update(stateMsg{"PAUSED"})
```

### 5.3 Custom messages

```go
// Sent by the hook goroutine when execution pauses.
type pauseMsg struct {
    pc       int
    line     int
    file     string
    funcName string
    frames   []goja.StackFrame
    scopes   []goja.Scope
    state    goja.VMState
}

// Sent when the JS program finishes or errors.
type finishedMsg struct {
    result goja.Value
    err    error
}

// Sent when the user toggles a breakpoint.
type toggleBreakpointMsg struct{ line int }
```

---

## 6. Hook Implementation — debuggerHook

The hook implements `goja.RuntimeHook` and bridges goja execution back into the
Bubble Tea program via a `chan tea.Msg`.

```go
type debuggerHook struct {
    goja.BaseRuntimeHook
    program   *tea.Program   // to send pauseMsg / finishedMsg
    mode      debugMode
    stepDepth int
    breakpoints map[string]map[int]bool
}

func (h *debuggerHook) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    frames := rt.CaptureCallStack(1, nil)
    pos := frames[0].Position()

    // Breakpoint check
    if h.breakpoints[pos.Filename][pos.Line] {
        h.sendPause(rt, pc, frames)
        return goja.HookResultPause
    }

    switch h.mode {
    case modeStepInto:
        h.sendPause(rt, pc, frames)
        return goja.HookResultPause
    case modeStepOver:
        state := rt.VMState()
        if state.CallDepth <= h.stepDepth {
            h.sendPause(rt, pc, frames)
            return goja.HookResultPause
        }
    }
    return goja.HookResultContinue
}

func (h *debuggerHook) sendPause(rt *goja.Runtime, pc int, frames []goja.StackFrame) {
    h.program.Send(pauseMsg{
        pc:       pc,
        line:     frames[0].Position().Line,
        file:     frames[0].Position().Filename,
        funcName: frames[0].FuncName(),
        frames:   frames,
        scopes:   rt.Scopes(),
        state:    rt.VMState(),
    })
}
```

**Thread safety:**
- goja runs JS on **one goroutine**.
- Bubble Tea’s `Update` loop runs on **another goroutine**.
- The only shared mutable state is `mode`, `stepDepth`, and `breakpoints`.
- All writes to those fields happen inside `DebuggerModel.Update`, which is
  serialised by Bubble Tea’s event loop.
- `OnInstruction` reads them; because goja is paused when the hook returns
  `HookResultPause`, and `Resume()` is only called from `Update`, there is no
  race.

---

## 7. Directory Layout

```
scripts/03-tui-debugger/
├── go.mod
├── main.go                    // entry point: flag parsing, tea.NewProgram
├── model.go                   // DebuggerModel (root)
├── hook.go                    // debuggerHook (RuntimeHook impl)
├── messages.go                // custom tea.Msg types
├── source/
│   └── source.go              // SourceModel
├── stack/
│   └── stack.go               // StackModel
├── scope/
│   └── scope.go               // ScopeModel
├── console/
│   └── console.go             // ConsoleModel
├── status/
│   └── status.go              // StatusBarModel
└── common/
    └── styles.go              // lipgloss style definitions
```

Each submodel package exports:
- A constructor `New(width, height) Model`
- `Update(msg tea.Msg) (tea.Model, tea.Cmd)`
- `View() string`
- Optionally: `SetWidth(w)`, `SetHeight(h)`, or custom `tea.Msg` handlers.

---

## 8. Implementation Phases

| Phase | What | Files touched | Commit msg |
|-------|------|---------------|------------|
| 1 | Scaffold `03-tui-debugger/` module, `go.mod`, `main.go` | `scripts/03-tui-debugger/*` | "scaffold: tui debugger module" |
| 2 | Implement `common/styles.go` and `messages.go` | `common/styles.go`, `messages.go` | "styles: lipgloss theme and shared messages" |
| 3 | Implement `SourceModel` with scroll, breakpoints, current line | `source/source.go` | "source: source viewer submodel" |
| 4 | Implement `StackModel` | `stack/stack.go` | "stack: call stack viewer submodel" |
| 5 | Implement `ScopeModel` | `scope/scope.go` | "scope: variable inspector submodel" |
| 6 | Implement `ConsoleModel` | `console/console.go` | "console: log output submodel" |
| 7 | Implement `StatusBarModel` | `status/status.go` | "status: status bar submodel" |
| 8 | Implement `debuggerHook` | `hook.go` | "hook: RuntimeHook bridge to bubbletea" |
| 9 | Implement `DebuggerModel` root composition | `model.go` | "root: compose submodels into debugger" |
| 10 | Wire `main.go`, run end-to-end, fix layout | `main.go`, `model.go` | "main: wire entry point and e2e test" |

---

## 9. Testing Strategy

1. **Unit-test each submodel** by sending it `tea.WindowSizeMsg` and custom
   messages, then asserting on `View()` output.
2. **Integration-test** the hook by creating a `goja.Runtime`, attaching the
   hook, running a small script, and verifying `pauseMsg` fields.
3. **Manual test** with the sample `demo.js` from `01-tracer-demo`.

---

## 10. Open Questions

1. Should arrow-key navigation move between stack frames, updating the scope
   inspector?  (Yes — v1: always show top frame; v2: navigate.)
2. Should the console capture `console.log` output from JS?  (Yes — requires
   injecting a custom `console` object into the runtime.)
3. How to handle multiple source files?  (Track `LoadedScripts()`, switch
   `SourceModel` source when the active file changes.)
4. Should we support mouse clicks for breakpoints?  (Bubble Tea supports mouse;
   v2 feature.)

---

*Document version: 2026-04-27*
*Ticket: GOJA-RUNTIMEHOOK-697*

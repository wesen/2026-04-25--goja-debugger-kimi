---
Title: ""
Ticket: ""
Status: ""
Topics: []
DocType: ""
Intent: ""
Owners: []
RelatedFiles:
    - Path: goja/builtin_promise.go
      Note: OnPromiseReaction hook in triggerPromiseReactions
    - Path: goja/runtime.go
      Note: Adds hook attachment
    - Path: goja/runtime_hook.go
      Note: Defines RuntimeHook interface and BaseRuntimeHook
    - Path: goja/runtime_hook_test.go
      Note: Comprehensive tests for all hook callbacks
    - Path: goja/vm.go
      Note: VM loop instrumentation
    - Path: ttmp/2026/04/26/GOJA-RUNTIMEHOOK-697--goja-runtimehook-pr-697-demo-and-analysis/scripts/01-tracer-demo/main.go
      Note: Runnable tracer demo exercising all hooks
ExternalSources: []
Summary: ""
LastUpdated: 0001-01-01T00:00:00Z
WhatFor: ""
WhenToUse: ""
---







# RuntimeHook PR #697: Deep Analysis and Intern Guide

## 1. Executive Summary

This document is a comprehensive guide to **PR #697** on the `dop251/goja` repository, which introduces the `RuntimeHook` API. The PR adds a minimal, low-overhead instrumentation interface to goja — a pure-Go ECMAScript 5.1+ engine — enabling developers to build **debuggers, profilers, tracers, coverage analyzers, and stepping executors** on top of the runtime.

The guide is written for a **new intern** who knows Go but has never worked on a JavaScript engine. Every concept is explained from first principles, with prose, diagrams, pseudocode, concrete file references, and runnable demos.

**Key takeaways:**
- `RuntimeHook` is a single Go interface with six callbacks.
- When no hook is attached, overhead is **one nil-pointer check per VM instruction**.
- Hooks can **pause execution** via `HookResultPause` and resume via `Runtime.Resume()`.
- New introspection APIs (`Scopes()`, `VMState()`, `LoadedScripts()`, `FindPCsForLine()`) expose runtime state previously invisible to callers.
- All changes are confined to `runtime.go`, `runtime_hook.go`, `vm.go`, and `builtin_promise.go`.

---

## 2. What is Goja?

Before we dive into hooks, we need to understand what goja is and how it executes JavaScript.

### 2.1 High-level description

**Goja** (`github.com/dop251/goja`) is an implementation of the ECMAScript 5.1 language specification (with some ES6+ features like `async/await`, `Promise`, arrow functions, `let`/`const`, classes, etc.) written entirely in Go. Unlike Node.js or a browser, goja is **embedded** — you import it as a Go package and create a `*goja.Runtime` inside your process.

Typical usage looks like this:

```go
package main

import "github.com/dop251/goja"

func main() {
    rt := goja.New()
    v, err := rt.RunString(`1 + 2`)
    if err != nil {
        panic(err)
    }
    fmt.Println(v.Export()) // 3
}
```

### 2.2 The execution pipeline

When goja runs a script, it passes through three stages:

1. **Parse** — The JavaScript source string is parsed by `github.com/dop251/goja/parser` into an AST (`ast.Program`).
2. **Compile** — The AST is compiled by `github.com/dop251/goja/compiler` into a `*Program`. A `Program` is **bytecode** — a slice of `instruction` values.
3. **Execute** — The `Runtime` creates a `vm` (virtual machine) and runs the bytecode in a loop.

```
┌─────────────┐    ┌─────────────┐    ┌─────────────┐
│   Source    │───▶│    AST      │───▶│  Bytecode   │
│  .js string │    │ ast.Program │    │  *Program   │
└─────────────┘    └─────────────┘    └─────────────┘
                                              │
                                              ▼
                                       ┌─────────────┐
                                       │    VM run() │
                                       │   loop      │
                                       └─────────────┘
```

### 2.3 Key types you must know

| Type | File | Role |
|------|------|------|
| `Runtime` | `runtime.go:181` | The public API surface. Owns the global object, the VM, the job queue, and now the hook. |
| `vm` | `vm.go:375` | The bytecode interpreter. Holds the stack, program counter, call stack, and execution state. |
| `Program` | `compiler.go:69` | Compiled bytecode. Contains `code []instruction`, source mapping, and function name. |
| `instruction` | `vm.go:404` | Interface with one method: `exec(*vm)`. Every bytecode op implements this. |
| `stash` | `vm.go:24` | A scope / environment record. Holds local variables, the `outer` link for closures, and optionally an `obj` for `with` or global scopes. |
| `Value` | `value.go` | Interface representing any JS value (number, string, object, undefined, etc.). |

---

## 3. Why Do We Need RuntimeHook?

### 3.1 The gap before PR #697

Before this PR, goja was essentially a **black box** once execution started. You could:
- Run a script (`RunString`, `RunScript`, `RunProgram`).
- Get the result or an error.
- Set a custom `FieldNameMapper`.
- Interrupt execution with `Runtime.Interrupt()`.

But you **could not**:
- Step through code instruction-by-instruction.
- Inspect live variable values mid-execution.
- Set breakpoints.
- Trace function calls and returns.
- Observe promise reactions as they are enqueued.
- Profile execution without modifying goja itself.

### 3.2 What PR #697 adds

PR #697 closes this gap by introducing a **hook interface** that the VM calls at well-defined execution points. Because goja is single-threaded per `Runtime` (the VM loop runs on one goroutine), the hook can safely inspect and even **pause** execution.

The design goals were:
- **Zero overhead when unused.** If no hook is set, the only cost is a nil check.
- **Single interface.** Matches goja's existing patterns (e.g., `FieldNameMapper`).
- **Pause/resume support.** Enables interactive debugging.
- **Minimal API surface.** No `eval` or variable mutation from the hook — just observation and control flow.

---

## 4. Architecture Deep Dive

### 4.1 The VM as a stack machine

Goja's VM is a **stack-based bytecode interpreter**. This means:
- Operands are pushed onto a `stack []Value`.
- Instructions pop operands, compute a result, and push the result back.
- There is no register file; everything flows through the stack.

The `vm` struct holds the machine state:

```go
type vm struct {
    r            *Runtime      // back-pointer to the Runtime
    prg          *Program      // currently executing program
    pc           int           // program counter (index into prg.code)
    stack        valueStack    // operand stack
    sp, sb, args int           // stack pointer, stack base, arg count

    stash     *stash           // current scope chain head
    callStack []context        // saved contexts for nested calls
    iterStack []iterStackItem  // iterator state
    refStack  []ref            // reference stack for assignments
    tryStack  []tryFrame       // try/catch/finally frames

    maxCallStackSize int
    // ... profiling, async, interrupt fields
}
```

**Key invariants:**
- `sp` is the next free slot on the stack.
- `sb` (stack base) marks the start of the current function's frame.
- `pc` is the index of the **next** instruction to execute.
- `stash` points to the current lexical environment.

### 4.2 The main execution loop

The heart of goja is `vm.run()` in `vm.go:634`:

```go
func (vm *vm) run() {
    for {
        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) {
            break
        }
        // ── HOOK: OnInstruction ──
        vm.prg.code[pc].exec(vm)
    }
}
```

This is a classic `fetch-decode-execute` loop, but "decode" is trivial because `prg.code[pc]` is already a typed `instruction` value — calling `.exec(vm)` dispatches to the correct method.

There is also `vm.runWithProfiler()` which wraps the loop with profiling counters. Both loops are instrumented with the `OnInstruction` hook.

### 4.3 Scopes and the stash chain

JavaScript scopes are represented by the `stash` struct:

```go
type stash struct {
    values    []Value                // indexed local variables
    extraArgs []Value                // rest parameters
    names     map[unistring.String]uint32  // name -> index in values
    obj       *Object                // if non-nil, this is a "with" or global scope
    outer     *stash                 // parent scope (closure chain)
    funcType  funcType               // function kind marker
}
```

When a function is called, a new `stash` is created and linked to its outer scope. Variable lookup walks the `outer` chain. The `vm.stash` field always points to the **innermost** active stash.

The `Scopes()` API (added by PR #697) walks this chain from `vm.stash` outward and builds a human-readable `[]Scope` slice.

### 4.4 Function calls and the call stack

When JavaScript calls a function, the VM:
1. Pushes `this`, the callee, and the arguments onto the stack.
2. The `call` instruction (`vm.go:3747`) pops the callee, resolves it to an `*Object`, and calls `obj.self.vmCall(vm, n)`.
3. `vmCall` creates a new `context` (saving the old `prg`, `pc`, `stash`, etc.) and pushes it onto `vm.callStack`.
4. **PR #697 adds** `vm.callFunctionEnterHook(n)` right after `vmCall` sets up the context.
5. Execution continues in the new function's bytecode.
6. When the function returns, the `_ret` instruction (`vm.go:3898`) restores the saved context from `vm.callStack`.
7. **PR #697 adds** `vm.callFunctionExitHook(retval)` before returning.

```
Caller                     Callee
  │     call instruction      │
  │ ───────────────────────▶  │
  │                           │ vmCall saves context
  │                           │ callFunctionEnterHook()
  │                           │ ... execute callee ...
  │                           │ _ret instruction
  │                           │ callFunctionExitHook()
  │ ◀───────────────────────  │ restore context
```

### 4.5 Exception handling and the try stack

JavaScript `try/catch/finally` is implemented with `tryFrame` values on `vm.tryStack`. Each frame records:
- `catchPos`: bytecode offset to jump to for catch block (or `-1` if none).
- `finallyPos`: bytecode offset for finally block (or `-1`).
- `sp`, `stash`: state to restore when entering the handler.

When `throw` is executed, `vm.handleThrow()` walks `tryStack` from top to bottom looking for a handler. **PR #697 adds** a hook call here to notify the debugger before unwinding.

---

## 5. The RuntimeHook API

### 5.1 Interface definition

The entire API lives in `runtime_hook.go`:

```go
type RuntimeHook interface {
    OnInstruction(rt *Runtime, pc int) HookResult
    OnFunctionEnter(rt *Runtime, name string, args []Value)
    OnFunctionExit(rt *Runtime, name string, result Value)
    OnException(rt *Runtime, exception *Exception, caught bool) HookResult
    OnPromiseReaction(rt *Runtime, promise *Object)
    OnVariableSet(rt *Runtime, name string, value Value, scope ScopeType)
}
```

### 5.2 HookResult

```go
type HookResult int

const (
    HookResultContinue HookResult = iota
    HookResultPause
)
```

- `HookResultContinue` — execution proceeds normally.
- `HookResultPause` — the VM **blocks** until another goroutine calls `Runtime.Resume()`.

### 5.3 BaseRuntimeHook

To avoid boilerplate, users embed `BaseRuntimeHook` and override only the methods they care about:

```go
type MyHook struct {
    goja.BaseRuntimeHook
}

func (h *MyHook) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    // custom logic
    return goja.HookResultContinue
}
```

This is idiomatic Go and matches patterns already used in goja (e.g., `FieldNameMapper`).

### 5.4 ScopeType

```go
type ScopeType int

const (
    ScopeLocal   ScopeType = iota // function locals
    ScopeClosure                  // captured variables
    ScopeBlock                    // let/const in a block
    ScopeGlobal                   // global object properties
    ScopeWith                     // with-statement object
)
```

---

## 6. Where Hooks Fire (Evidence-Based)

This section maps every hook callback to **exactly** where in the codebase it is invoked.

### 6.1 OnInstruction

**Location:** `vm.go:648` (inside `vm.run()`) and `vm.go:693` (inside `vm.runWithProfiler()`)

```go
// Runtime hook - only cost when hook attached
if h := vm.r.runtimeHook; h != nil {
    if h.OnInstruction(vm.r, pc) == HookResultPause {
        vm.r.debugPausedMutex.Lock()
        vm.r.debugPaused = true
        for vm.r.debugPaused {
            vm.r.debugPausedCond.Wait()
        }
        vm.r.debugPausedMutex.Unlock()
    }
}
vm.prg.code[pc].exec(vm)
```

**What it means:** This hook is called **before every single bytecode instruction** when a hook is attached. This is the most frequent callback and the one used for breakpoints and stepping.

**Performance note:** The compiler can inline this check. When `runtimeHook` is nil, the generated assembly is roughly:
```asm
    MOVQ  offset(Runtime.runtimeHook), AX
    TESTQ AX, AX
    JZ    skip_hook
```

### 6.2 OnFunctionEnter

**Location:** `vm.go:1019` (inside `vm.callFunctionEnterHook`)

Called from `call.exec()` (`vm.go:3760`) immediately after `obj.self.vmCall(vm, n)` sets up the new function context.

```go
func (vm *vm) callFunctionEnterHook(nArgs int) {
    if h := vm.r.runtimeHook; h != nil {
        var funcName string
        if vm.prg != nil {
            funcName = vm.prg.funcName.String()
        }
        args := make([]Value, nArgs)
        argStart := vm.sb + 2
        for i := 0; i < nArgs && argStart+i < vm.sp; i++ {
            args[i] = vm.stack[argStart+i]
        }
        h.OnFunctionEnter(vm.r, funcName, args)
    }
}
```

**Caveat:** The function name comes from `vm.prg.funcName`. For arrow functions and anonymous functions, this may be empty or `""`. For global code, `vm.prg.funcName` is `""`.

### 6.3 OnFunctionExit

**Location:** `vm.go:1039` (inside `vm.callFunctionExitHook`)

Called from `_ret.exec()` (`vm.go:4016`) before the return value is saved and the context is popped.

```go
func (vm *vm) callFunctionExitHook(result Value) {
    if h := vm.r.runtimeHook; h != nil {
        var funcName string
        if vm.prg != nil {
            funcName = vm.prg.funcName.String()
        }
        h.OnFunctionExit(vm.r, funcName, result)
    }
}
```

**Important:** If a function exits via **exception** rather than normal return, `OnFunctionExit` is **NOT** called. The exception path goes through `handleThrow`, which unwinds the stack without executing `_ret`. Debuggers should use `OnException` for abnormal exits.

### 6.4 OnException

**Location:** `vm.go:839` (inside `vm.handleThrow`)

```go
func (vm *vm) handleThrow(arg interface{}) *Exception {
    ex := vm.exceptionFromValue(arg)

    if h := vm.r.runtimeHook; h != nil && ex != nil {
        caught := false
        for i := len(vm.tryStack) - 1; i >= 0; i-- {
            tf := &vm.tryStack[i]
            if tf.catchPos >= 0 && tf.catchPos != tryPanicMarker {
                caught = true
                break
            }
        }
        if h.OnException(vm.r, ex, caught) == HookResultPause {
            // pause logic ...
        }
    }

    // ... unwind tryStack ...
}
```

**What `caught` means:** `caught == true` if there is an active `try/catch` frame that will handle this exception. `caught == false` means the exception will propagate to the top level and become a Go `error` returned by `RunString`.

### 6.5 OnPromiseReaction

**Location:** `builtin_promise.go:196` (inside `triggerPromiseReactions`)

```go
func (r *Runtime) triggerPromiseReactions(reactions []*promiseReaction, argument Value) {
    for _, reaction := range reactions {
        r.enqueuePromiseJob(r.newPromiseReactionJob(reaction, argument))
        if h := r.runtimeHook; h != nil && reaction.capability != nil {
            h.OnPromiseReaction(r, reaction.capability.promise)
        }
    }
}
```

**When it fires:** Whenever a `.then()` or `.catch()` handler is scheduled to run. Note that the handler itself has not executed yet — this is the **enqueue** event. To actually run promise jobs, you must call `rt.RunString("")` to drain the job queue.

### 6.6 OnVariableSet

**Location:** Six places in `vm.go`:

1. `initGlobalP.exec()` (`vm.go:2989`) — `var x = ...` at global scope.
2. `initGlobal.exec()` (`vm.go:3001`) — `var x = ...` at global scope (slightly different stack layout).
3. `_putValue.exec()` (`vm.go:3506`) — ordinary assignment (`x = ...`).
4. `_putValueP.exec()` (`vm.go:3534`) — assignment with stack pop.
5. `_initValueP.exec()` (`vm.go:3552`) — initialization with stack pop.

All follow the same pattern:

```go
value := vm.stack[vm.sp-1]
ref.set(value)
if h := vm.r.runtimeHook; h != nil {
    h.OnVariableSet(vm.r, ref.refname().String(), value, refScopeType(ref))
}
```

The `refScopeType` helper maps the `ref` interface implementation to a `ScopeType`:
- `*stashRef`, `*stashRefLex`, `*stashRefConst` → `ScopeLocal`
- `*objStrRef` with `binding == true` → `ScopeGlobal`
- everything else → `ScopeLocal`

**Caveat:** Not every variable mutation in JavaScript goes through `ref.set()`. Property assignments on objects (`obj.prop = 1`) use `objRef`, and while `refScopeType` returns `ScopeLocal` for those, the variable name will be the property key. This is acceptable for a first-pass instrumentation API but should be documented.

---

## 7. Introspection APIs

PR #697 adds several methods to `*Runtime` that let a hook (or external debugger) inspect the current execution state.

### 7.1 Scopes()

**File:** `runtime.go:1517`

```go
func (r *Runtime) Scopes() []Scope
```

Walks `vm.stash` → `outer` → ... and builds a slice of `Scope` structs:

```go
type Scope struct {
    Type      ScopeType
    Name      string
    Variables map[string]Value
}
```

**How it works:**
- If `stash.obj != nil` and `stash.obj == r.globalObject`, it's `ScopeGlobal`.
- If `stash.obj != nil` but not global, it's `ScopeWith`.
- If `stash.funcType != funcNone`, it's `ScopeLocal`.
- If the outer stash has `funcType != funcNone`, it's `ScopeBlock`.
- Otherwise, it's `ScopeClosure`.

Variables are read from:
- `stash.names` → `stash.values` for lexical scopes.
- `obj.self.stringKeys()` + `getStr()` for object-backed scopes.

**Usage in a debugger:**
```go
func (d *Debugger) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    if d.shouldPause {
        scopes := rt.Scopes()
        for _, s := range scopes {
            fmt.Printf("Scope: %s (%s)\n", s.Name, s.Type)
            for name, val := range s.Variables {
                fmt.Printf("  %s = %v\n", name, val)
            }
        }
        return goja.HookResultPause
    }
    return goja.HookResultContinue
}
```

### 7.2 VMState()

**File:** `runtime.go:1589`

```go
func (r *Runtime) VMState() VMState
```

Returns a snapshot of the VM registers:

```go
type VMState struct {
    PC        int  // program counter
    SP        int  // stack pointer
    SB        int  // stack base
    CallDepth int  // len(vm.callStack)
    TryDepth  int  // len(vm.tryStack)
    InAsync   bool // vm.curAsyncRunner != nil
}
```

This is useful for profiling (how deep is the call stack?) and for understanding async execution (`InAsync` is true when resuming after an `await`).

### 7.3 LoadedScripts()

**File:** `runtime.go:1618`

```go
func (r *Runtime) LoadedScripts() []LoadedScript
```

Returns all scripts that have been executed via `RunProgram()` in this runtime, deduplicated by filename:

```go
type LoadedScript struct {
    Name   string
    Source string
}
```

**How tracking works:** `RunProgram()` calls `r.trackProgram(p)` before execution. The program is appended to `r.loadedPrograms` if not already present. A mutex protects the slice.

### 7.4 FindPCsForLine()

**File:** `runtime.go:1649`

```go
func (r *Runtime) FindPCsForLine(filename string, line int) []int
```

Scans all loaded programs' `srcMap` entries and returns the program counter values whose source position matches the given file and line.

**Important limitation:** This only works for **top-level code** in programs run via `RunProgram`. Functions have their own internal `*Program` that is created during compilation but not tracked by `trackProgram()`. For breakpoints inside functions, the recommended approach is to use `OnInstruction` + `CaptureCallStack()` + `Position()`:

```go
func (d *Debugger) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    frames := rt.CaptureCallStack(1, nil)
    if len(frames) > 0 {
        pos := frames[0].Position()
        if pos.Filename == targetFile && pos.Line == targetLine {
            return goja.HookResultPause
        }
    }
    return goja.HookResultContinue
}
```

### 7.5 StackFrame additions

**File:** `runtime.go:247`

Two new methods were added to `StackFrame`:

```go
func (f *StackFrame) PC() int           // returns f.pc
func (f *StackFrame) SourceCode() string // returns f.prg.src.Source()
```

`PC()` is essential for correlating a stack frame with the `pc` passed to `OnInstruction`. `SourceCode()` lets a debugger show the entire source file for a frame.

---

## 8. The Pause / Resume Mechanism

### 8.1 Why sync.Cond?

The PR uses `sync.Cond` rather than a channel:

```go
type Runtime struct {
    debugPaused      bool
    debugPausedMutex sync.Mutex
    debugPausedCond  *sync.Cond
}
```

`sync.Cond` was chosen because:
- It avoids allocating a new channel.
- It allows **broadcast** semantics (in case multiple waiters ever exist).
- `Wait()` atomically releases the lock and blocks, then reacquires the lock on wakeup — exactly what we need for a predicate loop.

### 8.2 Pause flow

```
VM goroutine                              Debugger goroutine
────────────                              ──────────────────
   │                                            │
   │  h.OnInstruction(...)                      │
   │  returns HookResultPause                   │
   │      │                                     │
   │      ▼                                     │
   │  lock(debugPausedMutex)                    │
   │  debugPaused = true                        │
   │  for debugPaused {                         │
   │      cond.Wait()  ◀──── blocks ──────▶     │
   │  }                                         │  rt.Resume()
   │  unlock()                                  │      │
   │      │                                     │      ▼
   │      │                                     │  lock(debugPausedMutex)
   │      │                                     │  debugPaused = false
   │      │                                     │  cond.Broadcast()
   │      │                                     │  unlock()
   │      │◀────────── wakes up ────────────────│
   │  continue loop                             │
```

### 8.3 Thread safety rules

- `Runtime` is **not** safe for concurrent use in general. The VM assumes single-threaded execution.
- However, `Resume()` is explicitly designed to be called from **another goroutine** while the VM is paused.
- The `debugPausedMutex` and `sync.Cond` ensure that the `debugPaused` flag is observed consistently across goroutines.
- `IsPaused()` also takes the lock before reading `debugPaused`.

### 8.4 Resume error handling

```go
func (r *Runtime) Resume() error {
    r.debugPausedMutex.Lock()
    defer r.debugPausedMutex.Unlock()
    if !r.debugPaused {
        return errors.New("runtime is not paused")
    }
    r.debugPaused = false
    r.debugPausedCond.Broadcast()
    return nil
}
```

Calling `Resume()` when not paused returns an error. This prevents accidental double-resume.

---

## 9. Writing a Tracer: Step-by-Step

A **tracer** is the simplest useful hook: it prints events without pausing. This is great for understanding program flow and for logging.

### 9.1 Minimal tracer

```go
package main

import (
    "fmt"
    "github.com/dop251/goja"
)

type Tracer struct {
    goja.BaseRuntimeHook
    depth int
}

func (t *Tracer) OnFunctionEnter(rt *goja.Runtime, name string, args []goja.Value) {
    fmt.Printf("%s→ %s\n", indent(t.depth), name)
    t.depth++
}

func (t *Tracer) OnFunctionExit(rt *goja.Runtime, name string, result goja.Value) {
    t.depth--
    fmt.Printf("%s← %s = %s\n", indent(t.depth), name, result)
}

func indent(n int) string {
    // return n*"  "
}
```

### 9.2 Tracing variables

Add `OnVariableSet`:

```go
func (t *Tracer) OnVariableSet(rt *goja.Runtime, name string, val goja.Value, scope goja.ScopeType) {
    fmt.Printf("$ %s = %s  (%s)\n", name, val, scope)
}
```

### 9.3 Tracing exceptions

```go
func (t *Tracer) OnException(rt *goja.Runtime, ex *goja.Exception, caught bool) goja.HookResult {
    kind := "THROWN"
    if caught { kind = "CAUGHT" }
    fmt.Printf("! EXCEPTION [%s] %v\n", kind, ex.Value())
    return goja.HookResultContinue
}
```

### 9.4 Full runnable demo

See `scripts/01-tracer-demo/main.go` in this ticket. To run:

```bash
cd scripts/01-tracer-demo
go mod tidy
go run main.go
```

Expected output:
```
$ SET globalCounter = 0  (global)
→ ENTER add(2, 3)
← EXIT  add → 5
$ SET r1 = 5  (global)
→ ENTER greet(Goja)
← EXIT  greet → Hello, Goja
...
```

---

## 10. Writing a Debugger: Step-by-Step

A **debugger** uses `HookResultPause` to stop execution and lets a user inspect state.

### 10.1 Breakpoint debugger

```go
type BreakpointDebugger struct {
    goja.BaseRuntimeHook
    breakpoints map[string]map[int]bool
}

func (d *BreakpointDebugger) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    frames := rt.CaptureCallStack(1, nil)
    if len(frames) == 0 {
        return goja.HookResultContinue
    }
    pos := frames[0].Position()
    if d.breakpoints[pos.Filename][pos.Line] {
        fmt.Printf("Breakpoint hit at %s:%d\n", pos.Filename, pos.Line)
        return goja.HookResultPause
    }
    return goja.HookResultContinue
}
```

### 10.2 Step-over / step-into

- **Step-over:** Pause on the next instruction in the **same** function. Record `callDepth` and only pause when `callDepth <= originalDepth`.
- **Step-into:** Pause on the **very next** instruction, regardless of depth.

```go
func (d *Debugger) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
    if d.mode == StepOver {
        state := rt.VMState()
        if state.CallDepth > d.originalDepth {
            return goja.HookResultContinue // inside a call, skip
        }
    }
    // ... check if we moved to a new line ...
    return goja.HookResultPause
}
```

### 10.3 Interactive resume

Because `RunString` blocks the calling goroutine, the debugger must run JS in a separate goroutine:

```go
done := make(chan struct{})
go func() {
    _, err := rt.RunProgram(prg)
    // handle err
    close(done)
}()

// Main thread waits for pause, then shows UI
for {
    if rt.IsPaused() {
        showDebuggerUI(rt)
        cmd := readUserCommand()
        if cmd == "continue" {
            rt.Resume()
        }
    }
    select {
    case <-done:
        return
    case <-time.After(50 * time.Millisecond):
    }
}
```

### 10.4 Full runnable demo

See `scripts/02-step-debugger/main.go` in this ticket. To run:

```bash
cd scripts/02-step-debugger
go mod tidy
go run main.go
```

---

## 11. Testing Strategy

PR #697 includes `runtime_hook_test.go` with 1700+ lines of tests. Key patterns:

### 11.1 Mock hook pattern

```go
type testHook struct {
    onInstruction     func(rt *Runtime, pc int) HookResult
    onFunctionEnter   func(rt *Runtime, name string, args []Value)
    // ... etc
}

func (h *testHook) OnInstruction(rt *Runtime, pc int) HookResult {
    if h.onInstruction != nil {
        return h.onInstruction(rt, pc)
    }
    return HookResultContinue
}
// ... implement all interface methods ...
```

This pattern lets each test inject exactly the behavior it needs.

### 11.2 Pause/resume test pattern

```go
rt.SetRuntimeHook(h)
done := make(chan struct{})
go func() {
    rt.RunString(`var x = 1;`)
    close(done)
}()

time.Sleep(50 * time.Millisecond) // let it pause
if !rt.IsPaused() { t.Fatal("not paused") }
rt.Resume()
<-done
```

**Race considerations:**
- Always use a small `Sleep` or a busy-wait loop to give the VM goroutine time to reach the pause.
- Use a `sync.Mutex` to protect counters inspected from the main test goroutine.

### 11.3 What to test in your own hook

- All callbacks are invoked at least once.
- `HookResultPause` actually stops execution (use `IsPaused()`).
- `Resume()` allows execution to continue.
- Multiple pause/resume cycles work.
- `Scopes()` and `VMState()` return reasonable values when paused.
- No panic when hook is nil or detached mid-execution.

---

## 12. Performance Considerations

### 12.1 Zero-overhead claim

When no hook is attached, the generated code for the hot path is:

```go
if h := vm.r.runtimeHook; h != nil {
    // ...
}
```

Modern Go compilers (gc) inline the field access and emit a simple nil check. The branch predictor will learn that this branch is **never taken** when no hook is set, making the overhead effectively zero in steady-state execution.

### 12.2 Cost when a hook IS attached

- **OnInstruction:** Called before every bytecode instruction. This is the hottest path. Even a no-op hook adds function call overhead per instruction.
- **OnVariableSet:** Called on every assignment. Can be very frequent.
- **OnFunctionEnter/Exit:** Called on every function call/return. Overhead is proportional to call frequency.
- **OnException:** Only called when an exception is thrown. Negligible in normal code.
- **OnPromiseReaction:** Only called when promise reactions are enqueued. Negligible.

**Recommendation:** For production profiling, sample `OnInstruction` (e.g., only act on every Nth call) rather than processing every instruction.

### 12.3 Pause overhead

`sync.Cond.Wait()` parks the goroutine without busy-waiting. This is efficient — the OS scheduler is notified and the goroutine consumes no CPU while paused.

---

## 13. Risks, Open Questions, and Alternatives

### 13.1 Risks

1. **API stability.** `RuntimeHook` is a new public interface. If merged, any future changes are breaking changes. The current design is conservative but may need additions (e.g., `OnFunctionEnter` doesn't expose `this`).
2. **Function name accuracy.** `vm.prg.funcName` is empty for anonymous functions and arrow functions. Debuggers may need to map `pc` → AST to get meaningful names.
3. **Args accuracy.** `callFunctionEnterHook` reconstructs arguments from the stack. The stack layout assumptions (`argStart := vm.sb + 2`) are correct for the current compiler but are not a formal contract.
4. **Top-level vs function breakpoints.** `FindPCsForLine` does not work inside functions. This is documented but may surprise users.
5. **No hook for property reads.** There is no `OnVariableGet`. Coverage tools that need read tracking cannot use this API.

### 13.2 Open questions

- Should there be a `BeforeCompile` / `AfterCompile` hook for instrumentation at the AST level?
- Should `OnFunctionEnter` receive `this` and the callee object?
- Should there be an `OnAsyncAwait` hook for async stepping?
- How should hooks interact with `Runtime.Interrupt()`? Currently they are independent.

### 13.3 Alternatives considered

The PR description mentions:
- **Single interface vs. separate callbacks** — single interface was chosen for type safety and consistency with `FieldNameMapper`.
- **Channels vs. sync.Cond** — `sync.Cond` was chosen to avoid allocation.

Another alternative not explored: **bytecode rewriting.** A more powerful (and more complex) approach would be to rewrite the bytecode to inject probes. This would have zero overhead for uninstrumented code and could support more granular hooks, but it requires deep compiler changes.

---

## 14. File Reference Map

| File | Lines Changed | What changed |
|------|--------------|--------------|
| `runtime_hook.go` | +75 (new file) | `RuntimeHook` interface, `BaseRuntimeHook`, `HookResult`, `ScopeType`, `Scope`, `VMState`, `LoadedScript` definitions. |
| `runtime.go` | +264 | `Runtime` struct additions (`runtimeHook`, `debugPaused*`, `loadedPrograms*`), `SetRuntimeHook`, `GetRuntimeHook`, `Resume`, `IsPaused`, `Scopes`, `VMState`, `LoadedScripts`, `FindPCsForLine`, `trackProgram`, `StackFrame.PC`, `StackFrame.SourceCode`. |
| `vm.go` | +133 / -6 | `OnInstruction` in `run()` and `runWithProfiler()`, `handleThrow` exception hook, `callFunctionEnterHook`, `callFunctionExitHook`, `refScopeType`, `OnVariableSet` in `initGlobalP`, `initGlobal`, `_putValue`, `_putValueP`, `_initValueP`, `call.exec()`, `_ret.exec()`. |
| `builtin_promise.go` | +4 | `OnPromiseReaction` in `triggerPromiseReactions`. |
| `runtime_hook_test.go` | +1704 (new file) | Comprehensive tests for all hooks, pause/resume, scopes, VM state, call stack, breakpoints, promises, exceptions, recursion, arrow functions, async. |

---

## 15. Quick Start for a New Intern

1. **Clone and build:**
   ```bash
   git clone https://github.com/dop251/goja.git
   cd goja
   git fetch origin pull/697/head:pr697
   git checkout pr697
   go test ./... -count=1
   ```

2. **Run the built-in tests:**
   ```bash
   go test -run TestRuntimeHook -v
   go test -run TestBreakpoint -v
   ```

3. **Run the tracer demo in this ticket:**
   ```bash
   cd scripts/01-tracer-demo
   go run main.go
   ```

4. **Read the hook definitions:**
   ```bash
   cat runtime_hook.go
   ```

5. **Read the VM loop where OnInstruction fires:**
   ```bash
   sed -n '634,680p' vm.go
   ```

6. **Experiment:** Modify `scripts/01-tracer-demo/main.go` to print `VMState()` on every function enter. Re-run. Observe how `CallDepth` changes.

---

*Document version: 2026-04-26*
*Ticket: GOJA-RUNTIMEHOOK-697*

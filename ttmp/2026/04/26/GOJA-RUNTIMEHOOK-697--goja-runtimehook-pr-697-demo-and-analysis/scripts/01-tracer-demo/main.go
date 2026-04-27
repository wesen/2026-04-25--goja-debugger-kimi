// tracer-demo exercises the goja RuntimeHook API introduced in PR #697.
// It demonstrates all hook callbacks: OnInstruction, OnFunctionEnter,
// OnFunctionExit, OnException, OnPromiseReaction, and OnVariableSet.
//
// Usage: go run main.go
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/dop251/goja"
)

// Tracer implements goja.RuntimeHook and prints every event to stdout.
type Tracer struct {
	goja.BaseRuntimeHook
	indent int
}

func (t *Tracer) prefix() string {
	return strings.Repeat("  ", t.indent)
}

func (t *Tracer) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
	// Uncomment to see every VM instruction (very verbose):
	// fmt.Printf("%s[INST] pc=%d\n", t.prefix(), pc)
	return goja.HookResultContinue
}

func (t *Tracer) OnFunctionEnter(rt *goja.Runtime, name string, args []goja.Value) {
	argStrs := make([]string, 0, len(args))
	for _, a := range args {
		if a == nil {
			continue
		}
		argStrs = append(argStrs, a.String())
	}
	fmt.Printf("%s→ ENTER %s(%s)\n", t.prefix(), name, strings.Join(argStrs, ", "))
	t.indent++
}

func (t *Tracer) OnFunctionExit(rt *goja.Runtime, name string, result goja.Value) {
	t.indent--
	resultStr := "<nil>"
	if result != nil {
		resultStr = result.String()
	}
	fmt.Printf("%s← EXIT  %s → %s\n", t.prefix(), name, resultStr)
}

func (t *Tracer) OnException(rt *goja.Runtime, exception *goja.Exception, caught bool) goja.HookResult {
	status := "UNCAUGHT"
	if caught {
		status = "CAUGHT"
	}
	fmt.Printf("%s! EXCEPTION [%s] %v\n", t.prefix(), status, exception.Value())
	return goja.HookResultContinue
}

func (t *Tracer) OnPromiseReaction(rt *goja.Runtime, promise *goja.Object) {
	fmt.Printf("%s⚡ PROMISE reaction enqueued\n", t.prefix())
}

func (t *Tracer) OnVariableSet(rt *goja.Runtime, name string, value goja.Value, scope goja.ScopeType) {
	valStr := "<nil>"
	if value != nil {
		valStr = value.String()
	}
	fmt.Printf("%s$ SET %s = %s  (%s)\n", t.prefix(), name, valStr, scope.String())
}

func main() {
	rt := goja.New()
	tracer := &Tracer{}
	rt.SetRuntimeHook(tracer)

	script := `
// === Top-level variable assignments ===
var globalCounter = 0;
let localCounter = 10;

// === Function calls ===
function add(a, b) {
    var sum = a + b;
    return sum;
}
function greet(name) {
    return "Hello, " + name;
}
var r1 = add(2, 3);
var r2 = greet("Goja");

// === Exception handling ===
function risky(x) {
    if (x < 0) {
        throw new Error("negative!");
    }
    return x * 2;
}
try {
    risky(-1);
} catch (e) {
    // caught
}
var r3 = risky(5);

// === Promise reactions ===
Promise.resolve(42).then(function(v) {
    return v + 1;
});

// === Recursion ===
function factorial(n) {
    if (n <= 1) return 1;
    return n * factorial(n - 1);
}
var r4 = factorial(3);

// === Arrow functions ===
var multiply = (a, b) => a * b;
var r5 = multiply(7, 8);
`

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  RUNTIMEHOOK TRACER DEMO")
	fmt.Println("═══════════════════════════════════════════════")
	_, err := rt.RunScript("demo.js", script)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Runtime error: %v\n", err)
		os.Exit(1)
	}

	// Drain promise jobs so OnPromiseReaction fires
	rt.RunString("")

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  SCOPE INSPECTION")
	fmt.Println("═══════════════════════════════════════════════")
	scopes := rt.Scopes()
	fmt.Printf("Current scope chain has %d scope(s):\n", len(scopes))
	for i, s := range scopes {
		fmt.Printf("  [%d] %s (%s) → %d variable(s)\n", i, s.Name, s.Type.String(), len(s.Variables))
		for k, v := range s.Variables {
			fmt.Printf("      %s = %v\n", k, v)
		}
	}

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  VM STATE")
	fmt.Println("═══════════════════════════════════════════════")
	state := rt.VMState()
	fmt.Printf("PC=%d SP=%d SB=%d CallDepth=%d TryDepth=%d InAsync=%v\n",
		state.PC, state.SP, state.SB, state.CallDepth, state.TryDepth, state.InAsync)

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  LOADED SCRIPTS")
	fmt.Println("═══════════════════════════════════════════════")
	scripts := rt.LoadedScripts()
	for _, s := range scripts {
		lines := strings.Split(s.Source, "\n")
		fmt.Printf("%s (%d lines)\n", s.Name, len(lines))
	}

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  DONE")
	fmt.Println("═══════════════════════════════════════════════")
}

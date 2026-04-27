// step-debugger demonstrates pause/resume and step-through debugging.
// It sets a breakpoint on a specific line and allows single-stepping.
package main

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// StepDebugger implements a simple breakpoint + single-step debugger.
type StepDebugger struct {
	goja.BaseRuntimeHook
	mu          sync.Mutex
	breakpoints map[string]map[int]bool
	stepping    bool
	hitFile     string
	hitLine     int
	hitCount    int
}

func NewStepDebugger() *StepDebugger {
	return &StepDebugger{
		breakpoints: make(map[string]map[int]bool),
	}
}

func (d *StepDebugger) SetBreakpoint(file string, line int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.breakpoints[file] == nil {
		d.breakpoints[file] = make(map[int]bool)
	}
	d.breakpoints[file][line] = true
	fmt.Printf("[DEBUGGER] Breakpoint set at %s:%d\n", file, line)
}

func (d *StepDebugger) Step() {
	d.mu.Lock()
	d.stepping = true
	d.mu.Unlock()
}

func (d *StepDebugger) Continue() {
	d.mu.Lock()
	d.stepping = false
	d.mu.Unlock()
}

func (d *StepDebugger) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	frames := rt.CaptureCallStack(1, nil)
	if len(frames) == 0 {
		return goja.HookResultContinue
	}

	pos := frames[0].Position()
	if pos.Line == 0 {
		return goja.HookResultContinue
	}

	// In step mode, pause on every instruction that lands on a new line
	if d.stepping {
		// Always pause on first hit or when line changes
		if d.hitCount == 0 || pos.Filename != d.hitFile || pos.Line != d.hitLine {
			d.hitFile = pos.Filename
			d.hitLine = pos.Line
			d.hitCount++
			fmt.Printf("\n[DEBUGGER] Step %d: %s:%d  (pc=%d func=%s)\n",
				d.hitCount, pos.Filename, pos.Line, pc, frames[0].FuncName())
			// Print local variables
			scopes := rt.Scopes()
			for _, s := range scopes {
				if s.Type == goja.ScopeLocal && len(s.Variables) > 0 {
					fmt.Printf("  locals (%s):\n", s.Name)
					for k, v := range s.Variables {
						fmt.Printf("    %s = %v\n", k, v)
					}
				}
			}
			return goja.HookResultPause
		}
		return goja.HookResultContinue
	}

	// Breakpoint mode
	if d.breakpoints[pos.Filename] != nil && d.breakpoints[pos.Filename][pos.Line] {
		fmt.Printf("\n[DEBUGGER] BREAKPOINT HIT: %s:%d  (pc=%d func=%s)\n",
			pos.Filename, pos.Line, pc, frames[0].FuncName())
		return goja.HookResultPause
	}

	return goja.HookResultContinue
}

func main() {
	source := `function calculate(x) {
    var a = x * 2;
    var b = a + 10;
    var c = b / 3;
    return c;
}
var result = calculate(5);
`

	rt := goja.New()
	debugger := NewStepDebugger()
	rt.SetRuntimeHook(debugger)

	prg, err := goja.Compile("math.js", source, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Compile error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("  STEP DEBUGGER DEMO")
	fmt.Println("═══════════════════════════════════════════════")
	fmt.Println("Commands: s = step, c = continue, q = quit")
	fmt.Println()

	// Pre-set step mode before execution starts
	debugger.Step()

	done := make(chan struct{})
	go func() {
		rt.RunProgram(prg)
		close(done)
	}()

	// Wait for first pause
	for i := 0; i < 100; i++ {
		if rt.IsPaused() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Interactive command sequence
	commands := []string{"s", "s", "s", "s", "c"}
	cmdIdx := 0

	for {
		// Wait for pause or completion
		for i := 0; i < 200; i++ {
			if rt.IsPaused() {
				break
			}
			select {
			case <-done:
				fmt.Println("\n[DEBUGGER] Program finished.")
				return
			default:
				time.Sleep(10 * time.Millisecond)
			}
		}

		if !rt.IsPaused() {
			continue
		}

		if cmdIdx >= len(commands) {
			fmt.Println("\n[DEBUGGER] No more commands, continuing to end...")
			debugger.Continue()
			rt.Resume()
			break
		}

		cmd := commands[cmdIdx]
		cmdIdx++
		fmt.Printf("[DEBUGGER] > %s\n", cmd)

		switch cmd {
		case "s":
			debugger.Step()
			rt.Resume()
		case "c":
			debugger.Continue()
			rt.Resume()
		case "q":
			fmt.Println("[DEBUGGER] Quitting.")
			return
		}
	}

	<-done
	fmt.Println("\n[DEBUGGER] Execution complete.")
}

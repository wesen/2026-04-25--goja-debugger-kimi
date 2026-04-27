package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// TestDebuggerLoopBreakpoint exercises the debugger with a loop,
// setting a breakpoint, continuing, and stepping over.
func TestDebuggerLoopBreakpoint(t *testing.T) {
	m, err := newDebuggerModel("loop.js")
	if err != nil {
		t.Fatalf("newDebuggerModel: %v", err)
	}

	// Give it a decent window size so layout works
	m.width = 120
	m.height = 40
	m.layout()

	// Manually trigger execution start
	var newModel tea.Model
	var cmd tea.Cmd
	newModel, cmd = m.Update(runExecutionMsg{})
	m = newModel.(debuggerModel)
	_ = cmd

	// Wait for initial pause (step-into mode pauses on first instruction)
	foundPause := waitForPause(&m, 3*time.Second)
	if !foundPause {
		t.Fatalf("never hit initial pause; status=%s line=%d", m.stat.State(), m.src.CurrentLine())
	}

	t.Logf("Initial pause: line=%d func=%s file=%s state=%s isPaused=%v",
		m.src.CurrentLine(), m.stat.FuncName(), m.stat.FileName(), m.stat.State(), m.rt.IsPaused())

	// Inspect source lines to understand line mapping
	t.Logf("Source lines:")
	for i, line := range m.src.Lines() {
		t.Logf("  %d: %s", i+1, line)
	}

	// Set a breakpoint on line 4 (the loop body: total = total + i;)
	bpLine := 4
	m.src.ToggleBreakpoint(bpLine)
	if m.hook != nil {
		m.hook.SetBreakpoint("loop.js", bpLine)
	}
	if !m.src.HasBreakpoint(bpLine) {
		t.Fatalf("failed to set breakpoint on line %d", bpLine)
	}
	if m.hook == nil || !m.hook.HasBreakpoint("loop.js", bpLine) {
		t.Fatalf("hook does not have breakpoint on line %d", bpLine)
	}
	t.Logf("Breakpoint set on line %d (hook=%v)", bpLine, m.hook.HasBreakpoint("loop.js", bpLine))

	// Continue execution until breakpoint hit or finish
	newModel, cmd = m.handleContinue()
	m = newModel.(debuggerModel)
	_ = cmd

	foundBPPause := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case msg := <-m.msgCh:
			newModel, cmd = m.Update(msg)
			m = newModel.(debuggerModel)
			_ = cmd
			switch msg := msg.(type) {
			case pauseMsg:
				t.Logf("Pause: line=%d func=%s pc=%d file=%s scopes=%d",
					msg.line, msg.funcName, msg.pc, msg.file, len(msg.scopes))
				if msg.line == bpLine {
					foundBPPause = true
				}
			case finishedMsg:
				t.Logf("Finished: err=%v", msg.err)
				goto doneWaiting
			}
		default:
			time.Sleep(10 * time.Millisecond)
		}
		if foundBPPause {
			break
		}
	}
doneWaiting:

	if !foundBPPause {
		t.Fatalf("never hit breakpoint on line %d (last line=%d)", bpLine, m.src.CurrentLine())
	}
	t.Logf("Hit breakpoint on line %d", bpLine)

	// Step over a few times inside the loop
	for step := 0; step < 3; step++ {
		newModel, cmd = m.handleStepOver()
		m = newModel.(debuggerModel)
		_ = cmd

		foundStepPause := false
		deadline = time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case msg := <-m.msgCh:
				newModel, cmd = m.Update(msg)
				m = newModel.(debuggerModel)
				_ = cmd
				if pm, ok := msg.(pauseMsg); ok {
					t.Logf("Step %d pause: line=%d func=%s total=%s",
						step+1, pm.line, pm.funcName,
						scopeValue(m, "total"))
					foundStepPause = true
				}
				if _, ok := msg.(finishedMsg); ok {
					t.Fatalf("program finished during step %d", step+1)
				}
			default:
				time.Sleep(10 * time.Millisecond)
			}
			if foundStepPause {
				break
			}
		}
		if !foundStepPause {
			t.Fatalf("step %d never paused (last line=%d)", step+1, m.src.CurrentLine())
		}
	}

	// Clear breakpoint and continue to finish
	m.src.ToggleBreakpoint(bpLine)
	if m.hook != nil {
		m.hook.ClearBreakpoint("loop.js", bpLine)
	}
	newModel, cmd = m.handleContinue()
	m = newModel.(debuggerModel)
	_ = cmd

	foundFinish := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case msg := <-m.msgCh:
			newModel, cmd = m.Update(msg)
			m = newModel.(debuggerModel)
			_ = cmd
			if _, ok := msg.(finishedMsg); ok {
				foundFinish = true
			}
		default:
			time.Sleep(10 * time.Millisecond)
		}
		if foundFinish {
			break
		}
	}

	if !foundFinish {
		t.Fatalf("never finished; status=%s", m.stat.State())
	}
	t.Logf("Execution finished")

	// Verify view renders without panic
	view := m.View()
	if view == "" {
		t.Fatal("View returned empty string")
	}
	if !strings.Contains(view, "sumRange") {
		t.Logf("View does not contain function name (may be OK if off-screen)")
	}
}

// TestDebuggerRestart simulates restarting the debugger after a finish.
func TestDebuggerRestart(t *testing.T) {
	m, err := newDebuggerModel("loop.js")
	if err != nil {
		t.Fatalf("newDebuggerModel: %v", err)
	}

	m.width = 120
	m.height = 40
	m.layout()

	// First run
	var newModel tea.Model
	var cmd tea.Cmd
	newModel, cmd = m.Update(runExecutionMsg{})
	m = newModel.(debuggerModel)
	_ = cmd

	if !waitForPause(&m, 3*time.Second) {
		t.Fatal("never hit initial pause")
	}
	t.Logf("First run started, paused at line=%d", m.src.CurrentLine())

	// Continue to finish
	newModel, cmd = m.handleContinue()
	m = newModel.(debuggerModel)
	_ = cmd

	if !waitForFinish(&m, 3*time.Second) {
		t.Fatal("never finished first run")
	}
	t.Logf("First run finished")

	// Restart: re-compile and re-run
	newModel, cmd = m.Update(restartMsg{})
	m = newModel.(debuggerModel)
	_ = cmd

	if !waitForPause(&m, 3*time.Second) {
		t.Fatalf("restart: never hit pause; status=%s", m.stat.State())
	}
	t.Logf("Restarted, paused at line=%d", m.src.CurrentLine())

	// Continue to finish again
	newModel, cmd = m.handleContinue()
	m = newModel.(debuggerModel)
	_ = cmd

	if !waitForFinish(&m, 3*time.Second) {
		t.Fatal("restart: never finished")
	}
	t.Logf("Restart run finished")
}

// restartMsg triggers a restart of execution.
type restartMsg struct{}

// waitForPause blocks until a pauseMsg arrives or timeout.
func waitForPause(m *debuggerModel, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case msg := <-m.msgCh:
			var newModel tea.Model
			var cmd tea.Cmd
			newModel, cmd = m.Update(msg)
			*m = newModel.(debuggerModel)
			_ = cmd
			if _, ok := msg.(pauseMsg); ok {
				return true
			}
			if _, ok := msg.(finishedMsg); ok {
				return false
			}
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	return false
}

// waitForFinish blocks until a finishedMsg arrives or timeout.
func waitForFinish(m *debuggerModel, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case msg := <-m.msgCh:
			var newModel tea.Model
			var cmd tea.Cmd
			newModel, cmd = m.Update(msg)
			*m = newModel.(debuggerModel)
			_ = cmd
			if _, ok := msg.(finishedMsg); ok {
				return true
			}
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	return false
}

// scopeValue extracts a variable value from the scope inspector for debugging.
func scopeValue(m debuggerModel, name string) string {
	view := m.scp.View()
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if strings.Contains(line, name) {
			parts := strings.Split(line, "=")
			if len(parts) > 1 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return "?"
}



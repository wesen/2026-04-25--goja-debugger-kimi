package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dop251/goja"
	"tui-debugger/common"
	"tui-debugger/console"
	"tui-debugger/scope"
	"tui-debugger/source"
	"tui-debugger/stack"
	"tui-debugger/status"
)

// debuggerModel is the root Bubble Tea model composing all submodels.
type debuggerModel struct {
	src     source.Model
	stk     stack.Model
	scp     scope.Model
	con     console.Model
	stat    status.Model
	hook    *debuggerHook
	rt      *goja.Runtime
	program *goja.Program
	msgCh   chan tea.Msg
	width   int
	height  int
	done    bool
}

func newDebuggerModel(scriptPath string) (debuggerModel, error) {
	srcBytes, err := os.ReadFile(scriptPath)
	if err != nil {
		return debuggerModel{}, err
	}

	rt := goja.New()
	msgCh := make(chan tea.Msg, 100)

	m := debuggerModel{
		src:  source.New(0, 0),
		stk:  stack.New(0, 0),
		scp:  scope.New(0, 0),
		con:  console.New(0, 0),
		stat: status.New(0),
		rt:   rt,
		msgCh: msgCh,
	}

	// Pre-set source in source viewer
	m.src.SetSource(scriptPath, string(srcBytes))

	// Compile program
	prg, err := goja.Compile(scriptPath, string(srcBytes), false)
	if err != nil {
		return debuggerModel{}, fmt.Errorf("compile: %w", err)
	}
	m.program = prg

	return m, nil
}

func (m debuggerModel) Init() tea.Cmd {
	return tea.Batch(
		tea.WindowSize(),
		m.readMsgCh(),
		m.startExecution(),
	)
}

// readMsgCh returns a command that blocks reading from the message channel.
func (m debuggerModel) readMsgCh() tea.Cmd {
	return func() tea.Msg {
		if m.done {
			return nil
		}
		return <-m.msgCh
	}
}

// startExecution runs the JS program in a goroutine.
func (m debuggerModel) startExecution() tea.Cmd {
	return func() tea.Msg {
		// Small delay to let the UI render first
		return runExecutionMsg{}
	}
}

type runExecutionMsg struct{}

func (m debuggerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "f5":
			return m.handleContinue()
		case "f10":
			return m.handleStepOver()
		case "f11":
			return m.handleStepInto()
		case "f9":
			return m.handleToggleBreakpoint()
		}

	case runExecutionMsg:
		// Create hook and attach to runtime, then start execution
		m.hook = newDebuggerHook(m.msgCh)
		m.rt.SetRuntimeHook(m.hook)
		m.stat.SetState(status.StateRunning)
		m.con.Append("DBG", "Starting execution...")
		go func() {
			_, err := m.rt.RunProgram(m.program)
			if err != nil {
				m.msgCh <- finishedMsg{err: err}
			} else {
				m.msgCh <- finishedMsg{result: goja.Undefined()}
			}
		}()
		return m, m.readMsgCh()

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		return m, nil

	case pauseMsg:
		m.stat.SetState(status.StatePaused)
		m.stat.SetLocation(msg.pc, msg.line, msg.funcName, msg.file)
		m.src.SetCurrentLine(msg.line)

		// Convert goja.StackFrame to stack.FrameInfo
		var frames []stack.FrameInfo
		for _, f := range msg.frames {
			frames = append(frames, stack.FrameInfo{
				FuncName: f.FuncName(),
				File:     f.Position().Filename,
				Line:     f.Position().Line,
				PC:       f.PC(),
			})
		}
		m.stk.SetFrames(frames)

		// Convert goja.Scope to scope.ScopeInfo
		var scopes []scope.ScopeInfo
		for _, s := range msg.scopes {
			scopes = append(scopes, scope.ScopeInfo{
				Type:      s.Type,
				Name:      s.Name,
				Variables: s.Variables,
			})
		}
		m.scp.SetScopes(scopes)

		m.con.Append("DBG", fmt.Sprintf("Paused at %s:%d pc=%d func=%s", msg.file, msg.line, msg.pc, msg.funcName))
		return m, m.readMsgCh()

	case finishedMsg:
		m.stat.SetState(status.StateDone)
		m.done = true
		if msg.err != nil {
			m.con.Append("ERR", fmt.Sprintf("Error: %v", msg.err))
		} else {
			m.con.Append("JS", fmt.Sprintf("Finished"))
		}
		return m, nil

	case restartMsg:
		m.con.Append("DBG", "Restarting...")
		// Create new runtime and recompile
		rt := goja.New()
		m.rt = rt
		prg, err := goja.Compile(m.src.FileName(), strings.Join(m.src.Lines(), "\n"), false)
		if err != nil {
			m.con.Append("ERR", fmt.Sprintf("Compile error: %v", err))
			return m, nil
		}
		m.program = prg
		m.done = false
		m.stat.SetState(status.StateRunning)
		// Reset submodels
		m.src.SetCurrentLine(0)
		m.stk.SetFrames(nil)
		m.scp.SetScopes(nil)
		// Create new hook and start
		m.hook = newDebuggerHook(m.msgCh)
		m.rt.SetRuntimeHook(m.hook)
		go func() {
			_, err := m.rt.RunProgram(m.program)
			if err != nil {
				m.msgCh <- finishedMsg{err: err}
			} else {
				m.msgCh <- finishedMsg{result: goja.Undefined()}
			}
		}()
		return m, m.readMsgCh()

	case logMsg:
		m.con.Append(msg.tag, msg.text)
		return m, m.readMsgCh()
	}

	// Forward to submodels
	var cmds []tea.Cmd
	var model tea.Model
	var cmd tea.Cmd

	model, cmd = m.src.Update(msg)
	m.src = model.(source.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	model, cmd = m.stk.Update(msg)
	m.stk = model.(stack.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	model, cmd = m.scp.Update(msg)
	m.scp = model.(scope.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	model, cmd = m.con.Update(msg)
	m.con = model.(console.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	model, cmd = m.stat.Update(msg)
	m.stat = model.(status.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *debuggerModel) layout() {
	w := m.width
	h := m.height

	leftW := w * 3 / 5
	rightW := w - leftW

	mainH := h - 7
	consoleH := 5
	_ = consoleH
	_ = 2 // statusH

	srcH := mainH
	stkH := mainH / 2
	scpH := mainH - stkH

	m.src.SetSize(leftW-2, srcH-2)
	m.stk.SetSize(rightW-2, stkH-2)
	m.scp.SetSize(rightW-2, scpH-2)
	m.con.SetSize(w-2, 5-2)
	m.stat.SetWidth(w - 2)
}

func (m debuggerModel) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading..."
	}

	srcView := lipgloss.NewStyle().
		Width(m.width*3/5 - 2).
		Height(m.height - 7 - 2).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(common.ColorBorder).
		Padding(0, 1).
		Render(m.src.View())

	stkView := lipgloss.NewStyle().
		Width(m.width*2/5 - 2).
		Height((m.height-7)/2 - 2).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(common.ColorBorder).
		Padding(0, 1).
		Render(m.stk.View())

	scpView := lipgloss.NewStyle().
		Width(m.width*2/5 - 2).
		Height((m.height-7)/2 - 2).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(common.ColorBorder).
		Padding(0, 1).
		Render(m.scp.View())

	conView := lipgloss.NewStyle().
		Width(m.width - 2).
		Height(5 - 2).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(common.ColorBorder).
		Padding(0, 1).
		Render(m.con.View())

	statView := m.stat.View()

	rightCol := lipgloss.JoinVertical(lipgloss.Top, stkView, scpView)
	mainRow := lipgloss.JoinHorizontal(lipgloss.Top, srcView, rightCol)

	return lipgloss.JoinVertical(lipgloss.Top, mainRow, conView, statView)
}

func (m debuggerModel) handleContinue() (tea.Model, tea.Cmd) {
	if m.hook != nil {
		m.hook.mode = modeRun
	}
	m.stat.SetState(status.StateRunning)
	go func() {
		m.rt.Resume()
	}()
	return m, m.readMsgCh()
}

func (m debuggerModel) handleStepInto() (tea.Model, tea.Cmd) {
	if m.hook != nil {
		m.hook.mode = modeStepInto
	}
	m.stat.SetState(status.StateRunning)
	go func() {
		m.rt.Resume()
	}()
	return m, m.readMsgCh()
}

func (m debuggerModel) handleStepOver() (tea.Model, tea.Cmd) {
	if m.hook != nil {
		m.hook.mode = modeStepOver
		state := m.rt.VMState()
		m.hook.stepDepth = state.CallDepth
	}
	m.stat.SetState(status.StateRunning)
	go func() {
		m.rt.Resume()
	}()
	return m, m.readMsgCh()
}

func (m debuggerModel) handleToggleBreakpoint() (tea.Model, tea.Cmd) {
	line := m.src.CurrentLine()
	if line > 0 {
		m.src.ToggleBreakpoint(line)
		if m.hook != nil {
			if m.src.HasBreakpoint(line) {
				m.hook.SetBreakpoint(m.src.FileName(), line)
				m.con.Append("DBG", fmt.Sprintf("Breakpoint set at %s:%d", m.src.FileName(), line))
			} else {
				m.hook.ClearBreakpoint(m.src.FileName(), line)
				m.con.Append("DBG", fmt.Sprintf("Breakpoint cleared at %s:%d", m.src.FileName(), line))
			}
		}
	}
	return m, nil
}

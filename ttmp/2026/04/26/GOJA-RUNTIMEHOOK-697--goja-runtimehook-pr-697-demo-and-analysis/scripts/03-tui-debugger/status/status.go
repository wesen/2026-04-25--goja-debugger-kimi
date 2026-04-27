package status

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"tui-debugger/common"
)

// State represents execution state.
type State string

const (
	StateRunning State = "RUNNING"
	StatePaused  State = "PAUSED"
	StateDone    State = "FINISHED"
)

// Model displays the status bar.
type Model struct {
	state    State
	pc       int
	line     int
	funcName string
	fileName string
	width    int
}

// New creates a new status model.
func New(w int) Model {
	return Model{state: StateRunning, width: w}
}

// SetState updates execution state.
func (m *Model) SetState(s State) {
	m.state = s
}

// SetLocation updates current location.
func (m *Model) SetLocation(pc, line int, fn, file string) {
	m.pc = pc
	m.line = line
	m.funcName = fn
	m.fileName = file
}

// FuncName returns current function name.
func (m *Model) FuncName() string { return m.funcName }

// FileName returns current file name.
func (m *Model) FileName() string { return m.fileName }

// Line returns current line.
func (m *Model) Line() int { return m.line }

// PC returns current PC.
func (m *Model) PC() int { return m.pc }

// State returns execution state.
func (m *Model) State() State { return m.state }

// SetWidth updates width.
func (m *Model) SetWidth(w int) {
	m.width = w
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetWidth(msg.Width)
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 {
		return ""
	}

	var stateStr string
	switch m.state {
	case StateRunning:
		stateStr = common.StatusRunning.Render(string(m.state))
	case StatePaused:
		stateStr = common.StatusPaused.Render(string(m.state))
	case StateDone:
		stateStr = common.StatusDone.Render(string(m.state))
	}

	hints := common.StatusKeyHint.Render("[F5]Continue  [F10]StepOver  [F11]StepInto  [F9]ToggleBP  [Q]uit")
	loc := fmt.Sprintf("pc=%d line=%d func=%s file=%s", m.pc, m.line, m.funcName, m.fileName)
	loc = common.Base.Render(loc)

	// Two rows: hints on top, state+loc on bottom
	top := hints
	bottom := lipgloss.JoinHorizontal(lipgloss.Left, stateStr+"  ", loc)

	if len(top) > m.width {
		top = top[:m.width]
	}
	if len(bottom) > m.width {
		bottom = bottom[:m.width]
	}

	return strings.Join([]string{top, bottom}, "\n")
}

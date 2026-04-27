package stack

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"tui-debugger/common"
)

// FrameInfo holds display data for a stack frame.
type FrameInfo struct {
	FuncName string
	Args     []string
	File     string
	Line     int
	PC       int
}

// Model displays the JS call stack.
type Model struct {
	frames []FrameInfo
	cursor int
	width  int
	height int
}

// New creates a new stack model.
func New(w, h int) Model {
	return Model{width: w, height: h}
}

// SetFrames updates the displayed frames.
func (m *Model) SetFrames(frames []FrameInfo) {
	m.frames = frames
	if m.cursor >= len(frames) {
		m.cursor = 0
	}
}

// SetSize updates dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if len(m.frames) == 0 {
		return common.Base.Render("(no call stack)")
	}

	var b strings.Builder
	for i, f := range m.frames {
		if i >= m.height {
			break
		}
		argStr := ""
		if len(f.Args) > 0 {
			argStr = "(" + strings.Join(f.Args, ", ") + ")"
		}
		line := fmt.Sprintf("%d %s%s  %s:%d", i, f.FuncName, argStr, f.File, f.Line)
		if len(line) > m.width {
			line = line[:m.width]
		}
		if i == m.cursor {
			line = common.StackFrameSelected.Render(line)
		} else {
			line = common.StackFrame.Render(line)
		}
		b.WriteString(line)
		if i < len(m.frames)-1 && i < m.height-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

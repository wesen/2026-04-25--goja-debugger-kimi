package source

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"tui-debugger/common"
)

// Model displays source code with line numbers, breakpoints, and current line.
type Model struct {
	filename    string
	lines       []string
	breakpoints map[int]bool
	currentLine int
	offset      int
	width       int
	height      int
}

// New creates a new source model with the given dimensions.
func New(w, h int) Model {
	return Model{
		breakpoints: make(map[int]bool),
		width:       w,
		height:      h,
	}
}

// FileName returns the current source file name.
func (m *Model) FileName() string {
	return m.filename
}

// SetSource loads source code.
func (m *Model) SetSource(name, source string) {
	m.filename = name
	m.lines = strings.Split(source, "\n")
	m.offset = 0
	m.currentLine = 0
}

// CurrentLine returns the currently highlighted line.
func (m *Model) CurrentLine() int {
	return m.currentLine
}

// Lines returns the source lines.
func (m *Model) Lines() []string {
	return m.lines
}

// SetCurrentLine sets the execution line (1-based, 0 = none).
func (m *Model) SetCurrentLine(line int) {
	m.currentLine = line
	// Auto-scroll to keep current line in view
	if line > 0 {
		if line-1 < m.offset {
			m.offset = line - 1
		} else if line-1 >= m.offset+m.height {
			m.offset = line - m.height
		}
	}
}

// ToggleBreakpoint flips a breakpoint on a line (1-based).
func (m *Model) ToggleBreakpoint(line int) {
	m.breakpoints[line] = !m.breakpoints[line]
}

// HasBreakpoint reports whether a line has a breakpoint.
func (m *Model) HasBreakpoint(line int) bool {
	return m.breakpoints[line]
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

	var b strings.Builder
	maxLine := len(m.lines)
	if maxLine == 0 {
		return common.Base.Render("(no source loaded)")
	}

	contentW := m.width - 6 // line num width + margin

	for i := 0; i < m.height; i++ {
		lineIdx := m.offset + i
		if lineIdx >= maxLine {
			break
		}
		lineNum := lineIdx + 1
		isCurrent := lineNum == m.currentLine
		hasBP := m.breakpoints[lineNum]

		// Build prefix
		prefix := "  "
		if hasBP {
			prefix = common.SourceBreakpoint.Render("● ")
		} else if isCurrent {
			prefix = common.SourceCurrent.Render("▸ ")
		}

		lineText := m.lines[lineIdx]
		if len(lineText) > contentW {
			lineText = lineText[:contentW]
		}

		numStr := common.SourceLineNum.Render(fmt.Sprintf("%d", lineNum))
		if isCurrent {
			lineText = common.SourceCurrent.Render(lineText)
		} else {
			lineText = common.SourceLine.Render(lineText)
		}

		b.WriteString(prefix)
		b.WriteString(numStr)
		b.WriteString(" ")
		b.WriteString(lineText)
		if i < m.height-1 && lineIdx < maxLine-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

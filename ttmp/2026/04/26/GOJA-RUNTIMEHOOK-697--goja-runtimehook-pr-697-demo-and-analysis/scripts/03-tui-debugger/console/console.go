package console

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"tui-debugger/common"
)

// Entry is a single log line.
type Entry struct {
	Time time.Time
	Tag  string
	Text string
}

// Model displays log output.
type Model struct {
	entries []Entry
	offset  int
	width   int
	height  int
}

// New creates a new console model.
func New(w, h int) Model {
	return Model{width: w, height: h}
}

// Append adds a log entry.
func (m *Model) Append(tag, text string) {
	m.entries = append(m.entries, Entry{Time: time.Now(), Tag: tag, Text: text})
	// Auto-scroll to bottom
	if len(m.entries) > m.height {
		m.offset = len(m.entries) - m.height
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
	if len(m.entries) == 0 {
		return common.Base.Render("(no output)")
	}

	var b strings.Builder
	start := m.offset
	if start < 0 {
		start = 0
	}
	end := start + m.height
	if end > len(m.entries) {
		end = len(m.entries)
	}
	for i := start; i < end; i++ {
		e := m.entries[i]
		var tagStyled string
		switch e.Tag {
		case "DBG":
			tagStyled = common.ConsoleTagDebug.Render("[DBG]")
		case "ERR":
			tagStyled = common.ConsoleTagErr.Render("[ERR]")
		default:
			tagStyled = common.ConsoleTagJS.Render("[" + e.Tag + "]")
		}
		line := fmt.Sprintf("%s %s", tagStyled, e.Text)
		if len(line) > m.width {
			line = line[:m.width]
		}
		b.WriteString(line)
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

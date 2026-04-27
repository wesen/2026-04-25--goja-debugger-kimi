package scope

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dop251/goja"
	"tui-debugger/common"
)

// ScopeInfo holds display data for a scope.
type ScopeInfo struct {
	Type      goja.ScopeType
	Name      string
	Variables map[string]goja.Value
}

// Model displays the scope chain / variables.
type Model struct {
	scopes []ScopeInfo
	width  int
	height int
}

// New creates a new scope model.
func New(w, h int) Model {
	return Model{width: w, height: h}
}

// SetScopes updates displayed scopes.
func (m *Model) SetScopes(scopes []ScopeInfo) {
	m.scopes = scopes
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
	if len(m.scopes) == 0 {
		return common.Base.Render("(no scopes)")
	}

	var b strings.Builder
	linesUsed := 0
	for si, s := range m.scopes {
		if linesUsed >= m.height {
			break
		}
		header := fmt.Sprintf("%s (%s)", s.Type.String(), s.Name)
		b.WriteString(common.ScopeHeader.Render(header))
		linesUsed++
		if linesUsed >= m.height {
			break
		}
		for k, v := range s.Variables {
			valStr := "undefined"
			if v != nil {
				valStr = v.String()
			}
			line := fmt.Sprintf("  %s = %s", k, valStr)
			if len(line) > m.width {
				line = line[:m.width]
			}
			b.WriteString(common.ScopeVarName.Render("  "+k) + " = " + common.ScopeVarValue.Render(valStr))
			linesUsed++
			if linesUsed >= m.height {
				break
			}
			b.WriteString("\n")
		}
		if si < len(m.scopes)-1 {
			b.WriteString("\n")
			linesUsed++
		}
	}
	return b.String()
}

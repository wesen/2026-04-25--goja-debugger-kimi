package common

import "github.com/charmbracelet/lipgloss"

var (
	// Colors
	ColorCurrentLine = lipgloss.Color("#285577")
	ColorBreakpoint  = lipgloss.Color("#cc0000")
	ColorText        = lipgloss.Color("#eeeeee")
	ColorMuted       = lipgloss.Color("#888888")
	ColorBorder      = lipgloss.Color("#555555")
	ColorHighlight   = lipgloss.Color("#ffff00")
	ColorStatusRun   = lipgloss.Color("#00cc00")
	ColorStatusPause = lipgloss.Color("#ffaa00")
	ColorStatusDone  = lipgloss.Color("#888888")

	// Base styles
	Base = lipgloss.NewStyle().Foreground(ColorText)

	Border = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(ColorBorder)

	Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#ffffff")).
		Background(lipgloss.Color("#333333")).
		Padding(0, 1)

	// Source pane
	SourceLine = lipgloss.NewStyle().PaddingLeft(1)
	SourceLineNum = lipgloss.NewStyle().
		Foreground(ColorMuted).
		Width(4).
		Align(lipgloss.Right)
	SourceCurrent = lipgloss.NewStyle().
		Background(ColorCurrentLine).
		Bold(true)
	SourceBreakpoint = lipgloss.NewStyle().
		Foreground(ColorBreakpoint).
		Bold(true)

	// Stack pane
	StackFrameSelected = lipgloss.NewStyle().
		Background(ColorCurrentLine).
		Bold(true)
	StackFrame = lipgloss.NewStyle().
		Foreground(ColorText)

	// Scope pane
	ScopeHeader = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#aaddff"))
	ScopeVarName = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ffdd88"))
	ScopeVarValue = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#88ff88"))

	// Console
	ConsoleTagDebug = lipgloss.NewStyle().Foreground(lipgloss.Color("#8888ff"))
	ConsoleTagJS    = lipgloss.NewStyle().Foreground(lipgloss.Color("#88ff88"))
	ConsoleTagErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff8888"))

	// Status bar
	StatusRunning = lipgloss.NewStyle().Foreground(ColorStatusRun).Bold(true)
	StatusPaused  = lipgloss.NewStyle().Foreground(ColorStatusPause).Bold(true)
	StatusDone    = lipgloss.NewStyle().Foreground(ColorStatusDone).Bold(true)
	StatusKeyHint = lipgloss.NewStyle().Foreground(ColorMuted)
)

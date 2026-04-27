package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dop251/goja"
)

type debugMode int

const (
	modeRun debugMode = iota
	modeStepInto
	modeStepOver
)

// debuggerHook implements goja.RuntimeHook and sends messages on a channel.
type debuggerHook struct {
	goja.BaseRuntimeHook
	msgCh       chan tea.Msg
	mode        debugMode
	stepDepth   int
	breakpoints map[string]map[int]bool
}

func newDebuggerHook(msgCh chan tea.Msg) *debuggerHook {
	return &debuggerHook{
		msgCh:       msgCh,
		mode:        modeStepInto,
		breakpoints: make(map[string]map[int]bool),
	}
}

func (h *debuggerHook) SetBreakpoint(file string, line int) {
	if h.breakpoints[file] == nil {
		h.breakpoints[file] = make(map[int]bool)
	}
	h.breakpoints[file][line] = true
}

func (h *debuggerHook) ClearBreakpoint(file string, line int) {
	if h.breakpoints[file] != nil {
		delete(h.breakpoints[file], line)
	}
}

func (h *debuggerHook) HasBreakpoint(file string, line int) bool {
	return h.breakpoints[file][line]
}

func (h *debuggerHook) OnInstruction(rt *goja.Runtime, pc int) goja.HookResult {
	frames := rt.CaptureCallStack(1, nil)
	if len(frames) == 0 {
		return goja.HookResultContinue
	}

	pos := frames[0].Position()

	// Breakpoint check
	if h.breakpoints[pos.Filename][pos.Line] {
		h.sendPause(rt, pc, frames)
		return goja.HookResultPause
	}

	switch h.mode {
	case modeStepInto:
		h.sendPause(rt, pc, frames)
		return goja.HookResultPause
	case modeStepOver:
		state := rt.VMState()
		if state.CallDepth <= h.stepDepth {
			h.sendPause(rt, pc, frames)
			return goja.HookResultPause
		}
	}
	return goja.HookResultContinue
}

func (h *debuggerHook) OnException(rt *goja.Runtime, ex *goja.Exception, caught bool) goja.HookResult {
	tag := "DBG"
	if !caught {
		tag = "ERR"
	}
	select {
	case h.msgCh <- logMsg{tag: tag, text: "Exception: " + ex.String()}:
	default:
	}
	return goja.HookResultContinue
}

func (h *debuggerHook) sendPause(rt *goja.Runtime, pc int, frames []goja.StackFrame) {
	state := rt.VMState()
	select {
	case h.msgCh <- pauseMsg{
		pc:       pc,
		line:     frames[0].Position().Line,
		file:     frames[0].Position().Filename,
		funcName: frames[0].FuncName(),
		frames:   frames,
		scopes:   rt.Scopes(),
		state:    state,
	}:
	default:
	}
}

// logMsg is sent for console output.
type logMsg struct {
	tag  string
	text string
}

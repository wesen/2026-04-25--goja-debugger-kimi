package main

import (
	"github.com/dop251/goja"
)

// pauseMsg is sent by the hook when execution pauses.
type pauseMsg struct {
	pc       int
	line     int
	file     string
	funcName string
	frames   []goja.StackFrame
	scopes   []goja.Scope
	state    goja.VMState
}

// finishedMsg is sent when the JS program finishes or errors.
type finishedMsg struct {
	result goja.Value
	err    error
}

// toggleBreakpointMsg toggles a breakpoint on a line.
type toggleBreakpointMsg struct {
	line int
}

// setSourceMsg loads source into the source viewer.
type setSourceMsg struct {
	name   string
	source string
}

// stepIntoMsg, stepOverMsg, continueMsg are user commands.
type stepIntoMsg struct{}
type stepOverMsg struct{}
type continueMsg struct{}

// restartMsg triggers a restart of execution.
type restartMsg struct{}

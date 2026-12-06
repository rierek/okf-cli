// Package envelope is the one output path of every command that answers `--json`: the ordered
// JSON object (pyjson), the one-envelope runner, the call note and the next step. A
// command answers with exactly one envelope {command, ok, data, warnings, next, error} on stdout; its
// handler returns `data` and prints nothing in that mode, and a classified failure is an
// *okferr.Error whose optional result becomes `data`.
package envelope

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
)

// warnings are the notes of the running envelope call; nil in text mode.
var warnings *[]string

// Note is the one call-note path. message is the note text without the `note: ` prefix: a stderr
// line in text mode, an entry of the envelope's `warnings` while an envelope call runs.
func Note(message string) {
	if warnings == nil {
		fmt.Fprintln(os.Stderr, "note: "+message)
		return
	}
	*warnings = append(*warnings, message)
}

// next is the next step of the running envelope call; nil in text mode.
var next *string

// Next is the one next-step path: the single command or action a user or agent does next, as the
// last output of a command. It is a `Next: <step>` line on stdout in text mode and the envelope's
// `next` while an envelope call runs, where the last call wins.
func Next(step string) {
	if next == nil {
		stdio.Println("Next: " + step)
		return
	}
	*next = step
}

// Run runs call, prints the one envelope line to stdout and returns the exit code. command is the
// command as typed, a verb included (`find`, `ctx show`). A classified error becomes the envelope's
// error with its result as data. Any other error, or a panic, becomes an internal error whose text
// also goes to stderr, as the Python traceback did. The `error` object is {kind, code, message};
// the message falls back to the kind when empty.
func Run(command string, call func() (any, error)) int {
	notes := []string{}
	warnings = &notes
	var step string
	next = &step
	defer func() { warnings, next = nil, nil }()

	var data any
	var failure *okferr.Error
	func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "panic: %v\n%s", r, debug.Stack())
				failure = okferr.Newf(okferr.Internal, "panic: %v", r)
			}
		}()
		var err error
		if data, err = call(); err == nil {
			return
		}
		if !errors.As(err, &failure) {
			fmt.Fprintf(os.Stderr, "%T: %v\n", err, err)
			failure = okferr.Newf(okferr.Internal, "%T: %v", err, err)
		}
		data = failure.Result
	}()

	document, err := render(command, data, notes, step, failure)
	if err != nil { // data that JSON cannot hold
		fmt.Fprintln(os.Stderr, err)
		failure = okferr.New(okferr.Internal, err.Error())
		document, _ = render(command, nil, notes, step, failure)
	}
	stdio.Println(document)
	if failure != nil {
		return failure.Code()
	}
	return 0
}

func render(command string, data any, notes []string, step string, failure *okferr.Error) (string, error) {
	var errObj any
	if failure != nil {
		message := failure.Message
		if message == "" {
			message = string(failure.Kind)
		}
		errObj = pyjson.O("kind", string(failure.Kind), "code", failure.Code(), "message", message)
	}
	var nextObj any
	if step != "" {
		nextObj = step
	}
	out, err := pyjson.Marshal(pyjson.O("command", command, "ok", failure == nil, "data", data, "warnings", notes, "next", nextObj, "error", errObj))
	return string(out), err
}

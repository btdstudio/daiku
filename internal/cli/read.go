package cli

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/core/artifacts"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/jsonout"
	"github.com/btdstudio/daiku/internal/text"
)

// readCap is the largest file `read` shows: 1 MiB.
const readCap = 1 << 20

// readArgs is a parsed `read` command line.
type readArgs struct {
	change string
	ticket bool
	path   string
}

// parseRead parses [--change <c> | --ticket] <path>; ok is false on a usage error.
func parseRead(args []string) (a readArgs, ok bool) {
	hasChange, hasPath := false, false
	for i := 0; i < len(args); i++ {
		switch s := args[i]; {
		case s == "--ticket":
			if a.ticket {
				return a, false
			}
			a.ticket = true
		case s == "--change":
			if hasChange || i+1 >= len(args) {
				return a, false
			}
			i++
			a.change, hasChange = args[i], true
		case strings.HasPrefix(s, "-"):
			return a, false
		default:
			if hasPath {
				return a, false
			}
			a.path, hasPath = s, true
		}
	}
	if !hasPath || (hasChange && a.ticket) {
		return a, false
	}
	return a, true
}

// readText is the text of the file a names, or the failure to report.
func readText(root string, a readArgs) (string, *jsonout.Failure) {
	rel := a.path
	switch {
	case a.ticket:
		list, _, err := views.TicketsList(root, Env)
		if err != nil {
			return "", failureOf(err)
		}
		var raw []string
		for _, t := range list.Tickets {
			if shown(t.Path) == a.path {
				raw = append(raw, t.Path)
			}
		}
		switch len(raw) {
		case 0:
			return "", readFailure("NotATicket", "daiku: "+a.path+" isn't a ticket of this workspace")
		case 1:
			rel = raw[0]
		default:
			return "", readFailure("AmbiguousTicket", a.path+" names more than one ticket")
		}
	case a.change != "":
		list, _, err := artifacts.List(root, Env, a.change)
		if err != nil {
			return "", failureOf(err)
		}
		var raw []string
		for _, f := range list.Artifacts {
			if shown(f.Path) == a.path {
				raw = append(raw, f.Path)
			}
		}
		for _, p := range list.Other {
			if shown(p) == a.path {
				raw = append(raw, p)
			}
		}
		switch len(raw) {
		case 0:
			return "", readFailure("NotAnArtifact", a.path+" isn't a file of "+a.change)
		case 1:
			rel = raw[0]
		default:
			return "", readFailure("AmbiguousArtifact", a.path+" names more than one file of "+a.change)
		}
	}
	c, err := artifacts.ReadTextCapped(root, rel, readCap)
	if err != nil {
		return "", failureOf(err)
	}
	if c.TooLarge {
		f := readFailure("TooLarge", tooLargeMessage(c.Size))
		f.Error.Bytes = &c.Size
		return "", f
	}
	if !utf8.Valid(c.Text) {
		return "", readFailure("NotText", "file is not UTF-8 text")
	}
	return string(c.Text), nil
}

func shown(raw string) string { return text.Display(raw, text.Document) }

func failureOf(err error) *jsonout.Failure {
	f := jsonout.Fail(err)
	return &f
}

func readFailure(kind, message string) *jsonout.Failure {
	return &jsonout.Failure{Schema: jsonout.Schema, Error: jsonout.ErrorBody{Kind: kind, Message: message}}
}

// tooLargeMessage names size in MiB to one decimal, rounded half up.
func tooLargeMessage(size int64) string {
	tenths := (size*10 + 524288) / 1048576
	return fmt.Sprintf("file too large to show (%d.%d MiB)", tenths/10, tenths%10)
}

// jsonRead is `read --json`: one envelope.
func jsonRead(root string, rest []string) int {
	a, ok := parseRead(rest)
	if !ok {
		return usageErr(usageLine("read"))
	}
	s, f := readText(root, a)
	if f != nil {
		return writeEnvelope(*f, 1)
	}
	return writeEnvelope(jsonout.Ok(s, nil), 0)
}

// runRead is `read` as text: the file through Stdout, or the message on stderr.
func runRead(root string, args []string) int {
	a, ok := parseRead(args)
	if !ok {
		fmt.Fprintln(Stderr, usageLine("read"))
		return 1
	}
	s, f := readText(root, a)
	if f != nil {
		fmt.Fprintln(Stderr, f.Error.Message)
		return 1
	}
	_, _ = Stdout.Write([]byte(s))
	return 0
}

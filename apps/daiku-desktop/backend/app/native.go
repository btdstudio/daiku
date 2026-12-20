package app

import (
	"errors"
	"net/url"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Shell is the native helpers the page may use: a folder picker, the text
// clipboard and the default browser. NewShell returns the real one.
type Shell interface {
	// PickFolder returns the chosen folder, or "" when cancelled.
	PickFolder() (string, error)
	// ReadText returns the clipboard text and whether there was any.
	ReadText() (string, bool)
	// WriteText sets the clipboard text and says whether it worked.
	WriteText(string) bool
	// Open opens a URL in the default browser.
	Open(string) error
}

type wailsShell struct{ a *application.App }

// NewShell returns the Shell over a running Wails app.
func NewShell(a *application.App) Shell { return wailsShell{a} }

func (s wailsShell) PickFolder() (string, error) {
	return s.a.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection()
}

func (s wailsShell) ReadText() (string, bool) { return s.a.Clipboard.Text() }

func (s wailsShell) WriteText(text string) bool { return s.a.Clipboard.SetText(text) }

func (s wailsShell) Open(u string) error { return s.a.Browser.OpenURL(u) }

// SetShell sets the native helpers. Nil leaves them unavailable.
func SetShell(d *Desktop, s Shell) { d.shell = s }

var errNoShell = errors.New("native helpers are not available")

// OpenFolder shows the folder picker. It returns "" and nil when cancelled.
func (d *Desktop) OpenFolder() (string, error) {
	if d.shell == nil {
		return "", errNoShell
	}
	return d.shell.PickFolder()
}

// ClipboardRead is the clipboard text, or "" when there is none.
func (d *Desktop) ClipboardRead() string {
	if d.shell == nil {
		return ""
	}
	text, ok := d.shell.ReadText()
	if !ok {
		return ""
	}
	return text
}

// ClipboardWrite puts text on the clipboard.
func (d *Desktop) ClipboardWrite(text string) error {
	if d.shell == nil {
		return errNoShell
	}
	if !d.shell.WriteText(text) {
		return errors.New("clipboard write failed")
	}
	return nil
}

// OpenURL opens an https URL in the default browser. Any other URL is
// refused and nothing opens.
func (d *Desktop) OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("only https links with a host open")
	}
	if d.shell == nil {
		return errNoShell
	}
	return d.shell.Open(u.String())
}

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// Menu builds the app menu (Quit) and the Edit menu. The roles are listed
// here rather than taken from NewAppMenu and NewEditMenu, which add items
// the app does not want.
func Menu(_ *application.App) *application.Menu {
	m := application.NewMenu()

	appMenu := m.AddSubmenu("daiku")
	appMenu.AddRole(application.Quit)

	edit := m.AddSubmenu("Edit")
	edit.AddRole(application.Undo)
	edit.AddRole(application.Redo)
	edit.AddSeparator()
	edit.AddRole(application.Cut)
	edit.AddRole(application.Copy)
	edit.AddRole(application.Paste)
	edit.AddRole(application.SelectAll)
	return m
}

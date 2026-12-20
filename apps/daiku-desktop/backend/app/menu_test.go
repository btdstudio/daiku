package app

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestMenu(t *testing.T) {
	a := application.New(application.Options{Name: "daiku"})
	m := Menu(a)

	appMenu := m.ItemAt(0)
	if appMenu == nil || appMenu.Label() != "daiku" {
		t.Fatalf("first item = %v, want the daiku submenu", appMenu)
	}
	edit := m.ItemAt(1)
	if edit == nil || edit.Label() != "Edit" {
		t.Fatalf("second item = %v, want the Edit submenu", edit)
	}

	if appMenu.GetSubmenu().FindByRole(application.Quit) == nil {
		t.Error("app menu has no Quit")
	}
	for name, role := range map[string]application.Role{
		"Undo": application.Undo, "Redo": application.Redo, "Cut": application.Cut,
		"Copy": application.Copy, "Paste": application.Paste, "SelectAll": application.SelectAll,
	} {
		if edit.GetSubmenu().FindByRole(role) == nil {
			t.Errorf("Edit has no %s", name)
		}
		if appMenu.GetSubmenu().FindByRole(role) != nil {
			t.Errorf("app menu has %s", name)
		}
	}
}

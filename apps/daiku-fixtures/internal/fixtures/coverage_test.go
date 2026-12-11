package fixtures

import (
	"os"
	"slices"
	"testing"
)

const usageSample = `daiku — folder-driven planning workspace

Usage:
  daiku init [dir] [--no-git] [--force]    scaffold
  daiku source new --title <t> [--repo <path>]
                                           add an intake source to plan/00_intake/
  daiku gate <phase> <status> [--reason <r>]
  daiku tickets ready <id>... | --all [--force]
  daiku tickets mark-published <id> --external <tool>=<item-id>
  daiku tickets check                      validate every ticket
  daiku commit [git commit args]           commit what's staged
  daiku init                               again
`

func TestParsesCommandPaths(t *testing.T) {
	want := []string{"init", "source new", "gate", "tickets ready", "tickets mark-published", "tickets check", "commit"}
	if got := UsageEntries(usageSample); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCheckedInUsageIsAllUncoveredWithNoCases(t *testing.T) {
	data, err := os.ReadFile("../../../../fixtures/usage.txt")
	if err != nil {
		t.Fatal(err)
	}
	usage := string(data)
	entries := UsageEntries(usage)
	if len(entries) <= 40 {
		t.Fatalf("%q", entries)
	}
	for _, want := range []string{"init", "tickets mark-published", "repo doctor", "help"} {
		if !slices.Contains(entries, want) {
			t.Errorf("missing %s", want)
		}
	}
	if got := Uncovered(usage, nil); !slices.Equal(got, entries) {
		t.Errorf("uncovered %q", got)
	}
}

package ui

import (
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// text is s as a one-line frame of width w, styling stripped.
func text(s shown.Shown, w int) string {
	return strings.TrimRight(shown.Plain(shown.Frame([]shown.Shown{s}, w, 1)), " ")
}

func buildRow() line {
	return line{
		kind: kindRow, key: "k", selectable: true,
		icon: shown.Icon("half"), iconRole: shown.InBuild,
		id: shown.Show("S-0048"), idW: 6, nextW: 4, next: true,
		title: shown.Show("A rather long ticket title for fitting"),
		right: []part{
			{shown.Show("implement"), shown.InBuild}, {shown.Lit("lock"), shown.InBuild},
			{shown.Lit("published frozen"), shown.Dim}, {shown.Show("daiku"), shown.Dim},
		},
		drop: []int{3, 2},
	}
}

func TestFitBuildDropOrder(t *testing.T) {
	l := buildRow()
	var sawNoRepo, sawNoBadges, sawCut bool
	for w := 120; w >= 40; w-- {
		for _, sel := range []bool{false, true} {
			got := fit(l, w, sel)
			if n := shown.Width(got); n != w {
				t.Fatalf("w=%d: width %d", w, n)
			}
			s := text(got, w)
			for _, must := range []string{"S-0048", "implement", "lock", "Next"} {
				if !strings.Contains(s, must) {
					t.Errorf("w=%d: lost %q: %q", w, must, s)
				}
			}
			repo, badges := strings.Contains(s, "daiku"), strings.Contains(s, "published")
			cut := strings.Contains(s, "…")
			switch {
			case cut && (repo || badges):
				t.Errorf("w=%d: title cut while repo or badges stay: %q", w, s)
			case !repo && badges:
				sawNoRepo = true
			case !repo && !badges:
				sawNoBadges = true
			case repo && !badges:
				t.Errorf("w=%d: badges dropped before repo: %q", w, s)
			}
			sawCut = sawCut || cut
		}
	}
	if !sawNoRepo || !sawNoBadges || !sawCut {
		t.Errorf("drop stages not all reached: repo %v badges %v cut %v", sawNoRepo, sawNoBadges, sawCut)
	}
}

func TestFitPlanDropOrder(t *testing.T) {
	l := line{
		kind: kindRow, key: "p", selectable: true,
		icon: shown.Icon("open"), iconRole: shown.Ready, nextW: 4,
		title: shown.Show("3-billing"),
		right: []part{{shown.Show("intake"), shown.Dim}, {shown.Show("await-approval"), shown.Ready}},
		drop:  []int{1, 0},
	}
	for w := 60; w >= 24; w-- {
		got := fit(l, w, false)
		if shown.Width(got) != w {
			t.Fatalf("w=%d: width %d", w, shown.Width(got))
		}
		s := text(got, w)
		gate, phase := strings.Contains(s, "await-approval"), strings.Contains(s, "intake")
		if gate && !phase {
			t.Errorf("w=%d: phase dropped before the gate word: %q", w, s)
		}
		if !strings.Contains(s, "3-billing") || !strings.Contains(s, "○") {
			t.Errorf("w=%d: lost name or icon: %q", w, s)
		}
	}
}

func TestFitRefDropsStatusFirst(t *testing.T) {
	l := line{
		kind: kindRow, key: "idea:1", selectable: true,
		id: shown.Show("1"), idW: 1, title: shown.Show("Faster sync"),
		right: []part{{shown.Show("parked"), shown.Dim}}, drop: []int{0},
	}
	if s := text(fit(l, 40, false), 40); !strings.Contains(s, "parked") {
		t.Errorf("status missing at 40: %q", s)
	}
	if s := text(fit(l, 16, false), 16); strings.Contains(s, "parked") || !strings.Contains(s, "Faster") {
		t.Errorf("status should go first: %q", s)
	}
}

func TestFitWidthNeverExceeds(t *testing.T) {
	l := buildRow()
	l.title = shown.Show("日本語の題名とemoji 👨‍👩‍👧‍👦 and é marks that go on and on")
	for w := 1; w < 130; w++ {
		for _, sel := range []bool{false, true} {
			if n := shown.Width(fit(l, w, sel)); n > w {
				t.Fatalf("w=%d sel=%v: width %d", w, sel, n)
			}
		}
	}
}

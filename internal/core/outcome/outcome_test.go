package outcome

import "testing"

func TestWarningString(t *testing.T) {
	if got := (Warning{Message: "careful"}).String(); got != "careful" {
		t.Errorf("String() = %q", got)
	}
}

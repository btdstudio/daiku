package internal_test

import "testing"

func TestThrowaway(t *testing.T) {
	t.Fatal("fails on purpose: N-0101 checks that a red pull request can't merge")
}

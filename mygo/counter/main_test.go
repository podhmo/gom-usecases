package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCounter(t *testing.T) {
	tt := ui.NewTester(func() { view(struct{}{}) }, 320, 220)
	defer tt.Close()
	for _, label := range []string{"+1", "+1", "+1", "-1"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasExactText("2") {
		t.Errorf("texts=%q", tt.Texts())
	}
}

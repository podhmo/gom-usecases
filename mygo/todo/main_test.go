package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTodo(t *testing.T) {
	app := newApp(struct{}{})
	tt := ui.NewTester(func() { todoView(app) }, 420, 480)
	defer tt.Close()

	tt.Type("buy milk")
	tt.Key(0, ui.KeyEnter)
	tt.Type("write docs")
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	if got := len(app.Items.Peek()); got != 2 {
		t.Fatalf("items=%v texts=%q", app.Items.Peek(), tt.Texts())
	}
	if !tt.HasExactText("2 / 2 remaining") {
		t.Errorf("texts=%q", tt.Texts())
	}
	if err := tt.Click("buy milk"); err != nil {
		t.Fatal(err)
	}
	if !app.Items.Peek()[0].Done.Peek() || !tt.HasExactText("1 / 2 remaining") {
		t.Errorf("items=%v texts=%q", app.Items.Peek(), tt.Texts())
	}
	if err := tt.Click("Delete write docs"); err != nil {
		t.Fatal(err)
	}
	if got := len(app.Items.Peek()); got != 1 || !tt.HasExactText("0 / 1 remaining") {
		t.Errorf("items=%v texts=%q", app.Items.Peek(), tt.Texts())
	}
}

func TestTodoLongTitleKeepsDeleteReachable(t *testing.T) {
	app := newApp(struct{}{})
	tt := ui.NewTester(func() { todoView(app) }, 420, 480)
	defer tt.Close()

	long := strings.Repeat("x", 120)
	tt.Type(long)
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	r, ok := tt.Find("Delete " + long)
	if !ok {
		t.Fatalf("delete button not found: texts=%q", tt.Texts())
	}
	if right := r.X + r.W; right > 420 {
		t.Fatalf("delete button is outside the window: rect=%+v texts=%q", r, tt.Texts())
	}
	if err := tt.Click("Delete " + long); err != nil {
		t.Fatal(err)
	}
	if got := len(app.Items.Peek()); got != 0 {
		t.Fatalf("items=%v texts=%q", app.Items.Peek(), tt.Texts())
	}
}

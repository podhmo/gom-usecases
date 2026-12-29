// Package bridge hides mygo's instantiated generic signal and memo types
// behind ordinary Go types that Gom can import.
package bridge

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

type IntSignal struct {
	sig *ui.Signal[int64]
}

func NewIntSignal(initial int64) *IntSignal {
	return &IntSignal{sig: ui.NewSignal(initial)}
}

func (s *IntSignal) Update(fn func(int64) int64) {
	s.sig.Update(fn)
}

func (s *IntSignal) Get() int64 {
	return s.sig.Get()
}

func (s *IntSignal) Peek() int64 {
	return s.sig.Peek()
}

func (s *IntSignal) Any() any {
	return s.sig.Any()
}

func (s *IntSignal) Format(state fmt.State, verb rune) {
	s.sig.Format(state, verb)
}

type StringSignal struct {
	sig *ui.Signal[string]
}

func NewStringSignal(initial string) *StringSignal {
	return &StringSignal{sig: ui.NewSignal(initial)}
}

func (s *StringSignal) Get() string {
	return s.sig.Get()
}

func (s *StringSignal) Peek() string {
	return s.sig.Peek()
}

func (s *StringSignal) Set(v string) {
	s.sig.Set(v)
}

func (s *StringSignal) Any() any {
	return s.sig.Any()
}

func (s *StringSignal) Format(state fmt.State, verb rune) {
	s.sig.Format(state, verb)
}

type BoolSignal struct {
	sig *ui.Signal[bool]
}

func NewBoolSignal(initial bool) *BoolSignal {
	return &BoolSignal{sig: ui.NewSignal(initial)}
}

func (s *BoolSignal) Get() bool {
	return s.sig.Get()
}

func (s *BoolSignal) Peek() bool {
	return s.sig.Peek()
}

func (s *BoolSignal) Toggle() {
	s.sig.Update(func(v bool) bool { return !v })
}

func (s *BoolSignal) Any() any {
	return s.sig.Any()
}

func (s *BoolSignal) Format(state fmt.State, verb rune) {
	s.sig.Format(state, verb)
}

type Item struct {
	ID    int64
	Title string
	Done  *BoolSignal
}

func NewItem(id int64, title string) *Item {
	return &Item{ID: id, Title: title, Done: NewBoolSignal(false)}
}

type ItemListSignal struct {
	sig *ui.Signal[[]*Item]
}

func NewItemListSignal() *ItemListSignal {
	return &ItemListSignal{sig: ui.NewSignalFunc([]*Item(nil), nil)}
}

func (s *ItemListSignal) Get() []*Item {
	return s.sig.Get()
}

func (s *ItemListSignal) Peek() []*Item {
	return s.sig.Peek()
}

func (s *ItemListSignal) Set(items []*Item) {
	s.sig.Set(items)
}

func ForItems(items *ItemListSignal, key func(*Item) int64, row func(*Item)) {
	ui.For(items.sig, key, row)
}

func TextInput(value *StringSignal) *ui.TextInputElement {
	return ui.TextInput(value.sig)
}

func Checkbox(checked *BoolSignal, label string) ui.Element {
	return ui.Checkbox(checked.sig, label)
}

type IntMemo struct {
	memo *ui.Memo[int64]
}

func NewIntMemo(fn func() int64) *IntMemo {
	return &IntMemo{memo: ui.NewMemo(fn)}
}

func (m *IntMemo) Get() int64 {
	return m.memo.Get()
}

func (m *IntMemo) Any() any {
	return m.memo.Any()
}

func (m *IntMemo) Format(state fmt.State, verb rune) {
	m.memo.Format(state, verb)
}

func Placeholder(input *ui.TextInputElement, value string) *ui.TextInputElement {
	return input.Placeholder(value)
}

func Label(element ui.Element, label string) ui.Element {
	return element.Label(label)
}

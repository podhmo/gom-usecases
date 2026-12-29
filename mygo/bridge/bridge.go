// Package bridge keeps the small item model and constructors that are
// awkward to spell at the Gom/Go boundary. Reactive state itself uses
// mygo's generic ui.Signal and ui.Memo types directly from Gom.
package bridge

import "github.com/egoist/mygo/ui"

type Item struct {
	ID    int64
	Title string
	Done  *ui.Signal[bool]
}

func NewItem(id int64, title string) *Item {
	return &Item{ID: id, Title: title, Done: ui.NewSignal(false)}
}

package universe

import "testing"

func bar(id string, p float64) Price {
	return Price{Volume: 1000000, Symbol: id, Market: "TW", Open: p, Low: p, High: p, Close: p, FX: 1, Tradable: true}
}
func TestObservation(t *testing.T) {
	nodes := []Expr{{ID: "top", Op: "rank", Args: []string{"c"}}, {ID: "c", Op: "close"}, {ID: "lag", Op: "lag", Args: []string{"top"}, N: 1}, {ID: "after", Op: "then", Args: []string{"c", "c"}, N: 1}}
	e, err := compile(nodes)
	if err != nil {
		t.Fatal(err)
	}
	first := e.next(Frame{Bars: []Price{bar("A", 10), bar("B", 20)}})
	if first["top"]["A"] != 2 || len(first["lag"]) > 0 || first["after"]["A"] != 0 {
		t.Fatal(first)
	}
	second := e.next(Frame{Bars: []Price{bar("A", 30), bar("B", 15)}})
	if second["lag"]["A"] != 2 || second["top"]["A"] != 1 || second["after"]["A"] != 1 || first["top"]["A"] != 2 {
		t.Fatal(second)
	}
	if _, err = compile([]Expr{{ID: "c", Op: "abs", Args: []string{"c"}}}); err == nil {
		t.Fatal("cycle")
	}
}
func TestEventWindow(t *testing.T) {
	nodes := []Expr{{ID: "c", Op: "close"}, {ID: "v", Op: "constant", Value: 5}, {ID: "t", Op: "lt", Args: []string{"c", "v"}}}
	frames := []Frame{{"2023-01-03", []Price{bar("X", 8)}}, {"2023-01-04", []Price{bar("X", 4)}}, {"2023-01-05", []Price{bar("X", 12)}}}
	spec := EventSpec{Trigger: "t", Horizon: 1, Radius: 1, Threshold: 1, Direction: "up"}
	out, err := Explore(nodes, spec, frames[:2])
	if err != nil || out.Hits != 0 {
		t.Fatal(err, out)
	}
	out, err = Explore(nodes, spec, frames)
	if err != nil || out.Hits != 1 || *out.Cases[0].Lag != 0 || out.Controls != 1 {
		t.Fatal(err, out)
	}
}

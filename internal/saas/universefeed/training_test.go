package universefeed

import (
	"context"
	"testing"
)

func TestTrainingReferencePrecision(t *testing.T) {
	r := []string{"101年07月30日", "1219", "", "16.55", "15.28", "1.264286"}
	if !matchesReference(r, .5, 1.05) || matchesReference(r, .5, 1.04) {
		t.Fatal("TWSE truncated reference")
	}
	r[5] = "0.50"
	if matchesReference(r, .5, 1.05) {
		t.Fatal("contradictory adjustment")
	}
}
func TestTrainingActionBoundaries(t *testing.T) {
	for _, year := range []int{2011, 2018, 2021, 2027} {
		if TrainingActions(context.Background(), "TWT49U", year, nil, nil) == nil {
			t.Fatal("outside", year)
		}
	}
	f, r := make([]string, 17), make([]string, 17)
	f[15], f[16] = "員工紅利轉增資", "現金增資股數"
	r[15], r[16] = "125", "0"
	if normalizeOTC(f, r) != nil || r[15] != "0" {
		t.Fatal("employee bonus")
	}
	if normalizeOTC(f[:16], r) == nil {
		t.Fatal("missing rights column")
	}
}

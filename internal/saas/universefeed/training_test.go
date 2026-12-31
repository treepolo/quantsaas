package universefeed

import (
	"context"
	"testing"
)

func TestTrainingReferencePrecision(t *testing.T) {
	for _, tc := range []struct {
		row         []string
		cash, ratio float64
	}{
		{[]string{"101年08月10日", "1727", "", "20.25", "18.22", "2.020024"}, .4302, 1.0872},
		{[]string{"102年08月20日", "6206", "", "108.5", "95.94", "12.550821"}, 3.354574, 1.0958},
		{[]string{"103年07月22日", "6415", "", "298", "246.19", "51.808350"}, 2.9753, 1.1984},
		{[]string{"106年06月30日", "2395", "", "243", "215.19", "27.808997"}, 6.297712, 1.1},
		{[]string{"106年12月14日", "6452", "", "435.50", "373.00", "62.499999"}, 7.647058, 1.1471},
		{[]string{"106年09月27日", "8114", "", "149", "138.31", "10.689953"}, 7.943343, 1.0199},
	} {
		// A difference of 0.2 per thousand can still fall in the same
		// one-cent bin. Verify the precision fallback independently.
		if !trainingReference(tc.row, tc.cash, tc.ratio) || corroborateSharePrecision(tc.row, tc.cash, tc.ratio+.0002) || trainingReference(tc.row, tc.cash, tc.ratio+.002) || matchesReference(tc.row, tc.cash, tc.ratio) {
			t.Fatal(tc.row)
		}
		tc.row[5] = ""
		if trainingReference(tc.row, tc.cash, tc.ratio) {
			t.Fatal("missing total")
		}
	}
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

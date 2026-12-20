package marketdata

import (
	"testing"

	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

func TestParseTAIFEXTXCSV(t *testing.T) {
	utf8CSV := "交易日期,契約,到期月份(週別),開盤價,最高價,最低價,收盤價,漲跌價,漲跌%,成交量,結算價,未沖銷契約數,最後最佳買價,最後最佳賣價,歷史最高價,歷史最低價,是否因訊息面暫停交易,交易時段,價差對單式委託成交量\n" +
		"2026/12/15,TX,202612,28100,28250,28050,28200,+100,+0.36%,50000,28200,40000,28199,28201,28500,27000,,一般,0\n" +
		"2026/12/15,TX,202701,28200,28350,28150,28300,+100,+0.35%,2000,28300,10000,28299,28301,28500,27000,,一般,0\n" +
		"2026/12/15,TX,202612/202701,-100,-90,-110,-95,0,0%,1000,0,0,0,0,0,0,,一般,0\n" +
		"2026/12/15,TX,202612,28010,28120,27980,28090,+80,+0.29%,32000,28090,39000,28089,28091,28500,27000,,盤後,0\n"

	big5Bytes, _, err := transform.Bytes(traditionalchinese.Big5.NewEncoder(), []byte(utf8CSV))
	if err != nil {
		t.Fatalf("encode big5: %v", err)
	}

	dayMap, err := parseTAIFEXTXCSV(big5Bytes, "TX", false)
	if err != nil {
		t.Fatalf("parse day: %v", err)
	}
	if len(dayMap) != 1 {
		t.Fatalf("expected 1 day bar, got %d", len(dayMap))
	}
	for _, c := range dayMap {
		if c.expiry != "202612" || c.bar.Open != 28100 || c.bar.Close != 28200 || c.bar.Volume != 50000 {
			t.Fatalf("unexpected front-month day bar: %+v", c)
		}
	}

	mergedMap, err := parseTAIFEXTXCSV(big5Bytes, "TX", true)
	if err != nil {
		t.Fatalf("parse merged night+day: %v", err)
	}
	if len(mergedMap) != 1 {
		t.Fatalf("expected 1 merged bar, got %d", len(mergedMap))
	}
	for _, c := range mergedMap {
		if c.bar.Open != 28010 || c.bar.High != 28250 || c.bar.Low != 27980 || c.bar.Close != 28200 || c.bar.Volume != 82000 {
			t.Fatalf("unexpected merged night+day bar: %+v", c)
		}
	}
}

package universefeed

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type sourceTransport func(*http.Request) (*http.Response, error)

func (f sourceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDailyAndBackup(t *testing.T) {
	c := Client{AlpacaID: "fixture", AlpacaSecret: "fixture", MassiveKey: "fixture", HTTP: &http.Client{Transport: sourceTransport(func(r *http.Request) (*http.Response, error) {
		raw := `{"bars":{"A":[{"o":9,"l":8,"h":11,"c":10,"t":"2023-01-03T05:00:00Z"}]},"next_page_token":"more"}`
		if r.URL.Query().Get("page_token") == "more" {
			raw = `{"bars":{"B":[{"o":5,"l":4,"h":9,"c":6,"t":"2023-01-03T05:00:00Z"}]}}`
		}
		if r.URL.Host == "api.massive.com" {
			if r.URL.Query().Get("adjusted") != "false" {
				t.Fatal("adjusted")
			}
			raw = `{"status":"OK","resultsCount":1,"adjusted":false,"results":[{"T":"A","o":9,"l":8,"h":11,"c":10,"t":1672722000000}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Header: http.Header{}}, nil
	})}}
	a, e := c.Fetch(Request{Source: "alpaca", Symbol: "A,B,C", Date: "2023-01-03", End: "2023-01-04"}, time.Now())
	if e != nil || len(a.Quotes) != 2 || len(a.Gaps) != 1 {
		t.Fatal(a, e)
	}
	b, e := c.Fetch(Request{Source: "massive", Date: "2023-01-03"}, time.Now())
	if e != nil || len(b.Quotes) != 1 || a.Quotes[0].Close != b.Quotes[0].Close {
		t.Fatal(b, e)
	}
}

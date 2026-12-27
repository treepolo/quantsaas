package universefeed

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Page tokens only change query parameters. Credentials never follow a redirect.
func pages(client *http.Client, request *http.Request, r Request) (Batch, error) {
	var empty Batch
	seen := map[string]bool{}
	rows := map[string][]record{}
	names := strings.Split(r.Symbol, ",")
	wanted := map[string]bool{}
	for _, name := range names {
		if name == "" || wanted[name] {
			return empty, errors.New("代號重複或空白")
		}
		wanted[name] = true
	}
	for {
		resp, e := client.Do(request)
		if e != nil {
			return empty, errors.New("Alpaca 連線失敗")
		}
		var page struct {
			Bars map[string][]record
			Next string `json:"next_page_token"`
		}
		dec := json.NewDecoder(resp.Body)
		dec.UseNumber()
		e = dec.Decode(&page)
		end := dec.Decode(new(any))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return empty, fmt.Errorf("Alpaca HTTP %d", resp.StatusCode)
		}
		if e != nil || end != io.EOF || page.Bars == nil {
			return empty, errors.New("Alpaca 頁面不完整")
		}
		for name, col := range page.Bars {
			if !wanted[name] {
				return empty, errors.New("Alpaca 非預期代號")
			}
			rows[name] = append(rows[name], col...)
		}
		if page.Next == "" {
			break
		}
		if seen[page.Next] {
			return empty, errors.New("Alpaca 重複頁碼")
		}
		seen[page.Next] = true
		q := request.URL.Query()
		q.Set("page_token", page.Next)
		request.URL.RawQuery = q.Encode()
		time.Sleep(310 * time.Millisecond)
	}
	now := time.Now()
	b := Batch{RetrievedMS: now.UnixMilli()}
	for _, name := range names {
		if len(rows[name]) == 0 {
			b.Gaps = append(b.Gaps, Gap{r.Date, name, "無回傳行情"})
			continue
		}
		r.Symbol = name
		raw, e := json.Marshal(map[string]any{"bars": map[string][]record{name: rows[name]}})
		if e != nil {
			return empty, e
		}
		part, e := Decode(r, bytes.NewReader(raw), now)
		if e != nil {
			return empty, e
		}
		b.Quotes = append(b.Quotes, part.Quotes...)
		b.Gaps = append(b.Gaps, part.Gaps...)
	}
	if len(b.Quotes) == 0 {
		return empty, ErrNoQuotes
	}
	return b, nil
}

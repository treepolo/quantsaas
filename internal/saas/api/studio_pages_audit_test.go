package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
)

// Opt-in local read-only replay of the saved job. No route registration or workers.
func TestStudioSavedPages(t *testing.T) {
	path, id := os.Getenv("STUDIO_PAGES_DB"), os.Getenv("STUDIO_PAGES_ID")
	if path == "" || id == "" {
		t.Skip("local job replay")
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		t.Fatal("invalid job")
	}
	db, err := gorm.Open(sqlite.Open("file:"+path+"?mode=ro"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	defer sql.Close()
	var j store.ResearchJob
	if err = db.First(&j, n).Error; err != nil {
		t.Fatal(err)
	}
	var spec research.Request
	if err = json.Unmarshal(j.Input, &spec); err != nil {
		t.Fatal(err)
	}
	q := studioQueue{studioHandler: studioHandler{db, marketdata.NewService(db, nil)}}
	seen := map[int]bool{}
	pages, size, peak := 0, 0, 0
	for cursor := 0; cursor < j.Done; {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", fmt.Sprintf("/jobs/%d/results?cursor=%d&until=%d", n, cursor, j.Done), nil)
		c.Set("user_id", j.Owner)
		c.Params = gin.Params{{Key: "id", Value: id}}
		q.results(c)
		if w.Code != 200 {
			t.Fatalf("page %d: %.180s", cursor, w.Body.String())
		}
		var page struct {
			Next   int
			Points []research.Point
			ID     string
		}
		if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if page.ID != j.Digest || page.Next <= cursor || len(page.Points) != (page.Next-cursor)*len(spec.Instruments) {
			t.Fatal("page gap", cursor)
		}
		for i, p := range page.Points {
			if p.Analysis != nil || p.Outcome == "" {
				t.Fatal("unexpected payload")
			}
			if i%len(spec.Instruments) == 0 {
				if seen[p.Index] {
					t.Fatal("duplicate", p.Index)
				}
				seen[p.Index] = true
			}
		}
		pages++
		size += w.Body.Len()
		peak = max(peak, w.Body.Len())
		cursor = page.Next
	}
	if len(seen) != j.Done || pages == 0 {
		t.Fatal("missing candidates")
	}
	t.Logf("job=%d done=%d pages=%d summary_bytes=%d peak_page_bytes=%d", n, j.Done, pages, size, peak)
}

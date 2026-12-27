package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
)

func TestUniverseIsolation(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}, &store.UniverseNote{}); e != nil {
		t.Fatal(e)
	}
	q := &universeQueue{db: db, active: true, feeds: [2]bool{true, true}, builders: map[string]universeBuilder{"inventory": func(uint, json.RawMessage) (universeTask, error) {
		return universeInventory{{Symbol: "a"}, {Symbol: "b"}}, nil
	}}}
	router := gin.New()
	owner := uint(1)
	router.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() })
	q.routes(router.Group("/u"))
	call := func(path, body string, code int) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/u"+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	req := `{"kind":"inventory","input":{}}`
	for i := 0; i < 2; i++ {
		if !strings.Contains(call("/estimate", req, 200), `"ID":1`) {
			t.Fatal("duplicate")
		}
	}
	call("/runs/1/start", "{}", 200)
	call("/runs/1/pause", "{}", 200)
	q.drain()
	if !strings.Contains(call("/runs/1", "", 200), "paused") {
		t.Fatal("pause")
	}
	q.active = true
	call("/runs/1/resume", "{}", 200)
	q.drain()
	if !strings.Contains(call("/runs/1/results?offset=1&limit=1", "", 200), `"symbol":"b"`) {
		t.Fatal("results")
	}
	call("/runs/1/notes", `{"author":"AI","kind":"observation","body":"check","candidate":0}`, 201)
	call("/runs/1/start", "{}", 200)
	if !strings.Contains(call("/runs/1", "", 200), "completed") {
		t.Fatal("restarted")
	}
	owner = 2
	for _, part := range []string{"", "/results", "/notes"} {
		call(fmt.Sprint("/runs/1", part), "", 404)
	}
	call("/runs/1/resume", "{}", 404)
	call("/estimate", `{"parent":1}`, 404)
	if call("/runs", "", 200) != "[]" {
		t.Fatal("leak")
	}
	owner = 0
	call("/runs", "", 401)
}

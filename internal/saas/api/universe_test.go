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
	notifications := map[uint]string{}
	q.watch = func(id uint) func(string, int, int) {
		return func(status string, done, failed int) {
			notifications[id] = fmt.Sprintf("%s/%d/%d", status, done, failed)
		}
	}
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
	call("/capabilities", "", 200)
	call("/runs/1/trace/0?limit=1", "", 200)
	call("/runs/1/trace/2", "", 400)
	var child estimateView
	raw := call("/estimate", `{"parent":1,"input":{"X":2}}`, 200)
	if json.Unmarshal([]byte(raw), &child) != nil || child.ID <= 1 || len(child.Changed) != 1 || child.Changed[0] != "X" {
		t.Fatal("estimate delta")
	}
	tx := db.Model(&store.UniverseRun{}).Where("id=? AND status=?", child.ID, "estimated").Update("status", "running")
	if tx.Error != nil || tx.RowsAffected != 1 {
		t.Fatal(tx.Error, tx.RowsAffected)
	}
	q.active = true
	if e := q.recover(); e != nil {
		t.Fatal(e)
	}
	q.drain()
	if !strings.Contains(call(fmt.Sprintf("/runs/%d", child.ID), "", 200), "completed") {
		t.Fatal("recovery")
	}
	// Simulate a retained completed record from an older computation version.
	if err := db.Model(&store.UniverseRun{}).Where("id = ?", 1).Update("version", "universe-1").Error; err != nil {
		t.Fatal(err)
	}
	before := call("/runs/1/results", "", 200)
	call("/runs/1/start", "{}", 200)
	q.drain()
	if before != call("/runs/1/results", "", 200) || !strings.Contains(call("/runs/1", "", 200), "completed") {
		t.Fatal("old results rewritten")
	}
	var legacy store.UniverseRun
	if err := db.First(&legacy, 1).Error; err != nil || legacy.Version != "universe-1" {
		t.Fatal("old version overwritten", err)
	}
	// A partial run must retain its first result and reject a different calculator.
	partial := store.UniverseRun{Owner: 1, Version: "universe-1", Kind: "inventory", Digest: "old-partial", Input: []byte("{}"), Status: "queued", Done: 1, Total: 2}
	if err := db.Create(&partial).Error; err != nil {
		t.Fatal(err)
	}
	prior := store.UniverseResult{RunID: partial.ID, Step: 0, State: "valid", Summary: []byte(`{"symbol":"original"}`)}
	if err := db.Create(&prior).Error; err != nil {
		t.Fatal(err)
	}
	q.drain()
	var retained []store.UniverseResult
	if err := db.Where("run_id=?", partial.ID).Find(&retained).Error; err != nil || len(retained) != 1 || string(retained[0].Summary) != string(prior.Summary) {
		t.Fatal("mixed versions", err)
	}
	var stopped store.UniverseRun
	if err := db.First(&stopped, partial.ID).Error; err != nil || stopped.Status != "failed" || stopped.Done != 1 || stopped.Version != partial.Version || !strings.Contains(stopped.Message, "版本") {
		t.Fatal("missing version rejection", err, stopped.Status)
	}
	if notifications[1] != "completed/2/0" || notifications[partial.ID] != "failed/1/1" {
		t.Fatal(notifications)
	}
	crashed := store.UniverseRun{Kind: "panic-test", Owner: 1, Version: universeVersion, Total: 1, Status: "running", Digest: "panic-test", Input: []byte("{}")}
	if err := db.Create(&crashed).Error; err != nil {
		t.Fatal(err)
	}
	q.builders[crashed.Kind] = func(uint, json.RawMessage) (universeTask, error) { panic("simulated") }
	q.run(crashed)
	if err := db.First(&crashed, crashed.ID).Error; err != nil || crashed.Status != "failed" || notifications[crashed.ID] != "failed/0/1" {
		t.Fatal("crash not reported", err)
	}
	owner = 2
	for _, part := range []string{"", "/results", "/notes", "/trace/0"} {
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

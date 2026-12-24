package handler_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abs-rio09/DeskPilot/internal/handler"
	"github.com/abs-rio09/DeskPilot/internal/model"
	"github.com/abs-rio09/DeskPilot/internal/repository"
	"github.com/abs-rio09/DeskPilot/internal/service"
	"github.com/abs-rio09/DeskPilot/internal/worker"
)

func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func TestInvalidRequests(t *testing.T) {
	h := handler.New(&service.Service{})
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/messages", "{}", 400},
		{"POST", "/messages", `{"message_id":"some","extra":true}`, 400},
		{"POST", "/messages", `{} {}`, 400},
		{"GET", "/messages?limit=101", "", 400},
		{"GET", "/messages?status=no", "", 400},
		{"DELETE", "/messages/M-1", "", 405},
		{"GET", "/other", "", 404},
	} {
		w := request(h, tc.method, tc.path, tc.body)
		var msg struct{ Error string }
		if w.Code != tc.code || json.Unmarshal(w.Body.Bytes(), &msg) != nil || msg.Error == "" {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
}

type simulator struct{ posts, active, peak atomic.Int32 }

func (s *simulator) Decide(_ context.Context, _ string, orders []model.Order) (model.Suggestion, error) {
	n := s.active.Add(1)
	defer s.active.Add(-1)
	for peak := s.peak.Load(); n > peak; peak = s.peak.Load() {
		if s.peak.CompareAndSwap(peak, n) {
			break
		}
	}
	time.Sleep(80 * time.Millisecond)
	return model.Suggestion{Action: model.Action{Kind: model.Refund, OrderID: orders[0].ID, Amount: 5000}, Confidence: .99, Tokens: 20, Reason: "refund"}, nil
}

func (s *simulator) Execute(context.Context, string, model.Action) error        { s.posts.Add(1); return nil }
func (s *simulator) Lookup(context.Context, string, model.Action) (bool, error) { return false, nil }

// Use an isolated schema so the integration test can run alongside the API.
func TestReviewIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := fmt.Sprintf("deskpilot_test_%d", time.Now().UnixNano())
	if _, err = db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	var orders []model.Order
	for i := 1; i <= 8; i++ {
		orders = append(orders, model.Order{ID: fmt.Sprintf("DP-%d", i), Customer: fmt.Sprintf("C-%d", i), Paid: 5000, Status: "delivered", Delivered: "2026-12-17T10:00:00"})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, err := repository.Open(ctx, u.String(), orders)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if other, err := repository.Open(ctx, u.String(), orders); err == nil {
		other.Close()
		t.Fatal("second API acquired same queue")
	}
	sim := &simulator{}
	s := &service.Service{DB: store, AI: sim, Shop: sim, Now: time.Date(2026, 12, 20, 10, 10, 0, 0, time.UTC)}
	h := handler.New(s)
	post := func(path, body string, code int) {
		t.Helper()
		w := request(h, "POST", path, body)
		if w.Code != code {
			t.Fatalf("POST %s: got %d %s, want %d", path, w.Code, w.Body, code)
		}
	}
	for _, o := range orders {
		raw, _ := json.Marshal(model.Message{ID: o.ID, Customer: o.Customer, Text: "Please refund " + o.ID, Received: "2026-12-20T10:00:00"})
		post("/messages", string(raw), 202)
		post("/messages", string(raw), 200)
		post("/messages", strings.Replace(string(raw), "Please", "Kindly", 1), 409)
	}
	done := make(chan struct{})
	go func() { worker.Run(ctx, s); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(8 * time.Second)
	for {
		stats, err := store.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if stats.Review == 8 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %+v", stats)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sim.peak.Load() > 5 || sim.posts.Load() != 0 {
		t.Fatalf("peak=%d, posts=%d", sim.peak.Load(), sim.posts.Load())
	}
	post("/messages/DP-2/reject", "", 200)
	post("/messages/DP-2/approve", "", 409)
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- request(h, "POST", "/messages/DP-1/approve", "").Code }()
	}
	if a, b := <-codes, <-codes; !((a == 200 && b == 409) || (a == 409 && b == 200)) {
		t.Fatalf("approvals returned %d and %d", a, b)
	}
	if sim.posts.Load() != 1 {
		t.Fatalf("executed %d times", sim.posts.Load())
	}
	updated, err := store.Orders(ctx, "C-1")
	if err != nil || len(updated) != 1 || updated[0].Refunded != 5000 || updated[0].Pending != "" {
		t.Fatalf("balance: %+v %v", updated, err)
	}
	stats, err := store.Stats(ctx)
	if err != nil || stats.Calls != 8 || stats.Review != 8 || stats.Tokens != 160 {
		t.Fatalf("verdicts changed after review: %+v %v", stats, err)
	}
}

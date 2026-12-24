package shop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/abs-rio09/DeskPilot/internal/model"
)

func TestLostResponse(t *testing.T) {
	action := model.Action{Kind: model.Refund, OrderID: "DP-5", Amount: 300}
	for _, tc := range []struct {
		name    string
		status  int
		ledger  string
		posts   int32
		wantErr bool
	}{
		{"performed before 504", 504, "matched", 1, false},
		{"definitive 504 without entry", 504, "empty", 2, false},
		{"broken ledger", 504, "broken", 1, true},
		{"wrong action", 504, "wrong", 1, true},
		{"unknown failure", 500, "empty", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/execute":
					var e entry
					if json.NewDecoder(r.Body).Decode(&e) != nil || e != (entry{"M-5", action}) {
						t.Error("wrong shop request")
					}
					if posts.Add(1) == 1 {
						w.WriteHeader(tc.status)
						return
					}
					w.Write([]byte(`{"status":"done"}`))
				case "/v1/ledger":
					if r.URL.Query().Get("reference") != "M-5" {
						t.Error("missing reference")
					}
					switch tc.ledger {
					case "matched":
						json.NewEncoder(w).Encode([]entry{{"M-5", action}})
					case "empty":
						w.Write([]byte("[]"))
					case "broken":
						w.Write([]byte("null"))
					case "wrong":
						w.Write([]byte(`[{"reference":"M-5","action":"cancel_order"}]`))
					}
				default:
					t.Error("wrong route")
				}
			}))
			defer server.Close()
			c := Client{server.URL, server.Client()}
			err := c.Execute(context.Background(), "M-5", action)
			if (err != nil) != tc.wantErr || posts.Load() != tc.posts {
				t.Fatalf("err=%v posts=%d", err, posts.Load())
			}
		})
	}
}

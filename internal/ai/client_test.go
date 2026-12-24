package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRejectBadResponses(t *testing.T) {
	for _, mode := range []string{"slow", "unavailable", "broken", "inconsistent", "unknown", "trailing"} {
		t.Run(mode, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "slow":
					time.Sleep(100 * time.Millisecond)
				case "unavailable":
					w.WriteHeader(503)
				case "broken":
					w.Write([]byte("Sure! Here is the decision:"))
				case "inconsistent":
					w.Write([]byte(`{"action":"cancel_order","amount_bdt":500,"order_id":"DP-1","confidence":0.99,"reason":"cancel","tokens":10}`))
				case "unknown":
					w.Write([]byte(`{"action":"transfer","order_id":"DP-1","confidence":0.99,"reason":"send","tokens":1}`))
				case "trailing":
					w.Write([]byte(`{"action":"reply","confidence":0.99,"reason":"question","tokens":1} {}`))
				}
			}))
			defer s.Close()
			c := Client{s.URL, s.Client()}
			c.HTTP.Timeout = 50 * time.Millisecond
			if _, err := c.Decide(context.Background(), "hello", nil); err == nil {
				t.Fatal("expected model error")
			}
		})
	}
}

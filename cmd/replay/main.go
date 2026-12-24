// Command replay sends every delivery, then waits for one result per message.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/abs-rio09/DeskPilot/config"
	"github.com/abs-rio09/DeskPilot/internal/model"
)

type result struct {
	ID      string `json:"message_id"`
	Outcome string `json:"outcome"`
	OrderID string `json:"order_id"`
	Amount  int    `json:"amount_bdt"`
}

func main() {
	f, _, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	api := config.Env("API_URL", "http://127.0.0.1:3000")
	out, err := replay(ctx, api, f.Inbox)
	if err != nil {
		log.Fatal(err)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile("results.json", append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
	log.Printf("sent %d deliveries; wrote %d results", len(f.Inbox), len(out))
}

func replay(ctx context.Context, api string, inbox []model.Message) ([]result, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	request := func(method, path string, body []byte) (model.Ticket, error) {
		var t model.Ticket
		req, err := http.NewRequestWithContext(ctx, method, api+path, bytes.NewReader(body))
		if err != nil {
			return t, err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return t, err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 && res.StatusCode != 202 {
			return t, fmt.Errorf("%s %s: %s", method, path, res.Status)
		}
		err = json.NewDecoder(res.Body).Decode(&t)
		return t, err
	}
	var out []result
	seen := map[string]bool{}
	for _, m := range inbox {
		body, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		t, err := request("POST", "/messages", body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.ID, err)
		}
		if t.ID != m.ID {
			return nil, fmt.Errorf("unexpected receipt for %s", m.ID)
		}
		if !seen[m.ID] {
			out = append(out, result{ID: m.ID})
			seen[m.ID] = true
		}
	}
	for i, r := range out {
		for {
			t, err := request("GET", "/messages/"+url.PathEscape(r.ID), nil)
			if err != nil {
				return nil, err
			}
			if t.Outcome != "" {
				r.Outcome = t.Outcome
				if t.Proposed != nil && t.Outcome != model.Reply {
					r.OrderID, r.Amount = t.Proposed.OrderID, t.Proposed.Amount
				}
				out[i] = r
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return out, nil
}

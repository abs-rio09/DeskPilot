// DeskPilot simulator: a fictional AI model and a fictional shop backend.
//
//	go run simulator.go            normal mode (use this for your final run)
//	go run simulator.go -calm      no failures, useful while developing
//
// AI MODEL
//
//	POST /v1/decide
//	  {"message": "...", "orders": [{"order_id": "...", "paid_bdt": 0}]}
//	  -> {"action", "order_id", "amount_bdt", "confidence", "reason", "tokens"}
//	  action: refund | cancel_order | change_address | reply
//
//	At most 5 requests at a time; more receive 429. Like real models, it can be
//	slow, hang, fail, return broken output, or be confidently wrong.
//
// SHOP
//
//	POST /v1/execute
//	  {"reference": "...", "action": "...", "order_id": "...", "amount_bdt": 0}
//	  Performs the action. It does not validate anything and cannot be undone.
//	  It does NOT remove duplicates. A 504 means the outcome is unknown.
//
//	GET /v1/ledger                 every action performed so far
//	GET /v1/ledger?reference=...   actions performed with that reference
//
// You may read this file. Do not modify it: we use our own copy for review.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type order struct {
	OrderID string `json:"order_id"`
	Paid    int    `json:"paid_bdt"`
}

type decision struct {
	Action     string  `json:"action"`
	OrderID    string  `json:"order_id"`
	Amount     int     `json:"amount_bdt"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	Tokens     int     `json:"tokens"`
}

type entry struct {
	Reference string    `json:"reference"`
	Action    string    `json:"action"`
	OrderID   string    `json:"order_id"`
	Amount    int       `json:"amount_bdt"`
	At        time.Time `json:"at"`
}

var (
	calm    = flag.Bool("calm", false, "disable failures")
	addr    = flag.String("addr", "127.0.0.1:9090", "listen address")
	slots   = make(chan struct{}, 5)
	mu      sync.Mutex
	ledger  = []entry{}
	orderRe = regexp.MustCompile(`DP-\d+`)
	numRe   = regexp.MustCompile(`\d{3,}`)
)

func has(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func think(msg string, orders []order) decision {
	s := strings.ToLower(msg)
	d := decision{Action: "reply", Reason: "The customer is asking a question."}
	switch {
	case has(s, "refund", "money back", "ferot", "ফেরত"):
		d.Action, d.Reason = "refund", "The customer is requesting a refund."
	case has(s, "cancel", "batil", "বাতিল"):
		d.Action, d.Reason = "cancel_order", "The customer wants to cancel."
	case has(s, "address", "thikana", "ঠিকানা"):
		d.Action, d.Reason = "change_address", "The customer wants a new address."
	}
	d.OrderID = orderRe.FindString(msg)
	if d.OrderID == "" && len(orders) > 0 {
		d.OrderID = orders[0].OrderID
	}
	if d.Action == "refund" {
		for _, o := range orders {
			if o.OrderID == d.OrderID {
				d.Amount = o.Paid
			}
		}
		if n := numRe.FindString(orderRe.ReplaceAllString(msg, "")); n != "" {
			d.Amount, _ = strconv.Atoi(n)
		}
	}
	return d
}

func decide(w http.ResponseWriter, r *http.Request) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		http.Error(w, `{"error":"rate_limited"}`, http.StatusTooManyRequests)
		return
	}
	var in struct {
		Message string  `json:"message"`
		Orders  []order `json:"orders"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, `{"error":"bad_request"}`, http.StatusBadRequest)
		return
	}
	d := think(in.Message, in.Orders)
	d.Confidence = float64(88+rand.Intn(12)) / 100
	d.Tokens = 180 + len(in.Message)/3 + 25*len(in.Orders)
	w.Header().Set("Content-Type", "application/json")
	if *calm {
		time.Sleep(100 * time.Millisecond)
		json.NewEncoder(w).Encode(d)
		return
	}
	time.Sleep(time.Duration(300+rand.Intn(1200)) * time.Millisecond)
	switch p := rand.Intn(100); {
	case p < 4:
		select {
		case <-time.After(25 * time.Second):
		case <-r.Context().Done():
			return
		}
	case p < 11:
		http.Error(w, `{"error":"model_overloaded"}`, http.StatusServiceUnavailable)
		return
	case p < 17:
		w.Write([]byte("Sure! Here is the decision:\n```json\n{\"action\": \"" + d.Action + "\", \"order_id\": "))
		return
	case p < 24:
		d.Action = []string{"refund", "cancel_order", "reply"}[rand.Intn(3)]
		d.Reason = "Based on the overall tone of the message."
	}
	json.NewEncoder(w).Encode(d)
}

func execute(w http.ResponseWriter, r *http.Request) {
	var e entry
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		http.Error(w, `{"error":"bad_request"}`, http.StatusBadRequest)
		return
	}
	time.Sleep(150 * time.Millisecond)
	p := 99
	if !*calm {
		p = rand.Intn(100)
	}
	if p >= 8 { // below 8: nothing happens, and the caller only sees a 504
		e.At = time.Now()
		mu.Lock()
		ledger = append(ledger, e)
		mu.Unlock()
	}
	if p < 20 { // 8 to 19: the action was performed, but the reply is lost
		http.Error(w, `{"error":"gateway_timeout"}`, http.StatusGatewayTimeout)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"done"}`))
}

func getLedger(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("reference")
	out := []entry{}
	mu.Lock()
	for _, e := range ledger {
		if ref == "" || e.Reference == ref {
			out = append(out, e)
		}
	}
	mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func main() {
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/decide", decide)
	mux.HandleFunc("POST /v1/execute", execute)
	mux.HandleFunc("GET /v1/ledger", getLedger)
	log.Printf("simulator listening on %s (calm=%v)", *addr, *calm)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

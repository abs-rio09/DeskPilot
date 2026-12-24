package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abs-rio09/DeskPilot/config"
	"github.com/abs-rio09/DeskPilot/internal/model"
	"github.com/abs-rio09/DeskPilot/internal/service"
)

type api struct{ s *service.Service }

func New(s *service.Service) http.Handler {
	a := api{s}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /messages", a.create)
	mux.HandleFunc("GET /messages", a.list)
	mux.HandleFunc("GET /messages/{id}", a.get)
	mux.HandleFunc("POST /messages/{id}/approve", a.review)
	mux.HandleFunc("POST /messages/{id}/reject", a.review)
	mux.HandleFunc("GET /ai/stats", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.DB.Stats(r.Context())
		result(w, v, err)
	})
	for path, methods := range map[string]string{"/messages": "GET, POST", "/messages/{id}": "GET", "/messages/{id}/approve": "POST", "/messages/{id}/reject": "POST", "/ai/stats": "GET"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", methods)
			fail(w, 405, "method not allowed")
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "route not found") })
	return mux
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "error", err)
	}
}
func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}
func result(w http.ResponseWriter, v any, err error) {
	switch {
	case err == nil:
		send(w, 200, v)
	case errors.Is(err, model.ErrNotFound):
		fail(w, 404, err.Error())
	case errors.Is(err, model.ErrConflict), errors.Is(err, model.ErrNotReview):
		fail(w, 409, err.Error())
	case errors.Is(err, model.ErrInvalid):
		fail(w, 422, err.Error())
	default:
		slog.Error("request failed", "error", err)
		fail(w, 500, "internal server error")
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "expected one JSON object of at most 32 KiB with valid fields")
		return false
	}
	return true
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func (a api) create(w http.ResponseWriter, r *http.Request) {
	var m model.Message
	if !decode(w, r, &m) {
		return
	}
	_, err := time.Parse(config.TimeLayout, m.Received)
	if err != nil || !idPattern.MatchString(m.ID) || !idPattern.MatchString(m.Customer) || strings.TrimSpace(m.Text) == "" || len(m.Text) > 8192 || strings.ContainsRune(m.Text, 0) {
		fail(w, 400, "require message_id, customer_id, received_at (YYYY-MM-DDTHH:MM:SS) and nonempty text up to 8192 bytes")
		return
	}
	t, created, err := a.s.DB.Insert(r.Context(), m)
	if err != nil {
		result(w, nil, err)
		return
	}
	w.Header().Set("Location", "/messages/"+t.ID)
	if created {
		send(w, 202, t)
	} else {
		send(w, 200, t)
	}
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	t, err := a.s.DB.Get(r.Context(), r.PathValue("id"))
	result(w, t, err)
}

func number(s string, fallback, max int) int {
	if s == "" {
		return fallback
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > max {
		return 0
	}
	return n
}

func (a api) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	page, size := number(q.Get("page"), 1, 1000000), number(q.Get("limit"), 20, 100)
	if page == 0 || size == 0 || !slices.Contains([]string{"", model.Queued, model.Processing, model.Executing, model.Completed, model.Review, model.Blocked, model.Rejected, model.Uncertain}, status) {
		fail(w, 400, "invalid status, page (1-1000000) or limit (1-100)")
		return
	}
	items, err := a.s.DB.List(r.Context(), status, size, (page-1)*size)
	result(w, map[string]any{"messages": items, "page": page, "limit": size}, err)
}

func (a api) review(w http.ResponseWriter, r *http.Request) {
	approve := strings.HasSuffix(r.URL.Path, "/approve")
	var action *model.Action
	if r.ContentLength != 0 {
		if !decode(w, r, &action) {
			return
		}
		if action == nil || !approve && *action != (model.Action{}) {
			fail(w, 400, "unexpected review body")
			return
		}
		if *action == (model.Action{}) {
			action = nil
		}
	}
	t, err := a.s.Review(r.Context(), r.PathValue("id"), approve, action)
	result(w, t, err)
}

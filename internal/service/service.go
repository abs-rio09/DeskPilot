package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/abs-rio09/DeskPilot/internal/model"
	"github.com/abs-rio09/DeskPilot/internal/repository"
)

type AI interface {
	Decide(context.Context, string, []model.Order) (model.Suggestion, error)
}
type Shop interface {
	Execute(context.Context, string, model.Action) error
	Lookup(context.Context, string, model.Action) (bool, error)
}

type Service struct {
	DB   *repository.Store
	AI   AI
	Shop Shop
	Now  time.Time
}

func (s *Service) Process(ctx context.Context, t model.Ticket) error {
	orders, err := s.DB.Orders(ctx, t.Customer)
	if err != nil {
		return err
	}
	in := interpret(t.Text, orders)
	var suggestion *model.Suggestion
	var checks []string
	for attempt := 1; attempt <= 3; attempt++ {
		start := time.Now()
		d, callErr := s.AI.Decide(ctx, t.Text, orders)
		call := model.Call{MS: time.Since(start).Milliseconds(), Failed: callErr != nil}
		if d.Tokens > 0 && d.Tokens <= 1000000 {
			call.Tokens = d.Tokens
		}
		if callErr == nil {
			call.Disagreed = in.action.Kind != model.Human && (in.action.Kind != d.Kind || (d.Kind != model.Reply && in.action != d.Action))
		}
		if err := s.DB.Record(ctx, t.ID, call); err != nil {
			return err
		}
		if callErr != nil {
			slog.Warn("model call failed", "id", t.ID, "attempt", attempt, "error", callErr)
			checks = append(checks, "model call failed or malformed")
		} else {
			suggestion = &d
			if d.Kind == in.action.Kind || in.action.Kind == model.Human || in.action.Kind == model.Reply {
				break
			}
			checks = append(checks, "model action disagreed with request")
		}
		if attempt < 3 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 100 * time.Millisecond):
			}
		}
	}
	ready, err := s.DB.Decide(ctx, t.ID, model.Processing, func(current *model.Ticket, orders []model.Order, history []model.Ticket) error {
		current.Suggestion, current.Checks = suggestion, checks
		evaluate(current, orders, history, s.Now)
		switch current.Status {
		case model.Blocked, model.Review:
			current.Verdict = current.Status
		default:
			current.Verdict = "accepted"
		}
		return nil
	})
	if err != nil {
		return err
	}
	_, err = s.dispatch(ctx, ready, false)
	return err
}

func (s *Service) Review(ctx context.Context, id string, approve bool, clarification *model.Action) (model.Ticket, error) {
	t, err := s.DB.Decide(ctx, id, model.Review, func(t *model.Ticket, orders []model.Order, history []model.Ticket) error {
		if !approve {
			stop(t, model.Rejected, "rejected by reviewer")
			return nil
		}
		if t.Proposed == nil {
			t.Proposed = clarification
		}
		if t.Proposed == nil {
			return fmt.Errorf("%w: specify a clarified action or reject", model.ErrInvalid)
		}
		if clarification != nil && *clarification != *t.Proposed {
			return fmt.Errorf("%w: cannot change a pending proposal", model.ErrInvalid)
		}
		if err := check(t, *t.Proposed, orders, history, s.Now); err != nil {
			return fmt.Errorf("%w: %v", model.ErrInvalid, err)
		}
		t.Status, t.Reason, t.Outcome = model.Executing, "approved by reviewer", ""
		t.Checks = append(t.Checks, t.Reason)
		return nil
	})
	if err != nil {
		return t, err
	}
	// A reviewer disconnecting after commit must not orphan the reservation.
	return s.dispatch(context.WithoutCancel(ctx), t, false)
}

func (s *Service) dispatch(ctx context.Context, t model.Ticket, recovering bool) (model.Ticket, error) {
	if t.Status != model.Executing {
		return t, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var err error
	if recovering {
		var found bool
		found, err = s.Shop.Lookup(ctx, t.ID, *t.Proposed)
		if err == nil && !found {
			err = errors.New("no receipt after restart")
		}
	} else {
		err = s.Shop.Execute(ctx, t.ID, *t.Proposed)
	}
	if err != nil {
		slog.Error("shop result unresolved", "id", t.ID, "error", err)
		t.Status, t.Outcome, t.Reason = model.Uncertain, model.Human, "shop result unknown; order reserved for reconciliation"
	} else {
		t.Status, t.Outcome, t.Reason = model.Completed, t.Proposed.Kind, "shop confirmed execution"
	}
	t.Checks = append(t.Checks, t.Reason)
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelSave()
	return t, s.DB.Finish(saveCtx, t)
}

// Recover never resends a POST that might already have reached the shop.
func (s *Service) Recover(ctx context.Context) error {
	for {
		tickets, err := s.DB.List(ctx, model.Executing, 50, 0)
		if err != nil || len(tickets) == 0 {
			return err
		}
		for _, t := range tickets {
			if _, err := s.dispatch(ctx, t, true); err != nil {
				return err
			}
		}
	}
}

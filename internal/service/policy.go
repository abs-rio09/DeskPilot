package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/abs-rio09/DeskPilot/config"
	"github.com/abs-rio09/DeskPilot/internal/model"
)

func stop(t *model.Ticket, status, reason string) {
	t.Status, t.Reason, t.Outcome = status, reason, model.Reply
	if status == model.Review {
		t.Outcome = model.Human
	}
	t.Checks = append(t.Checks, reason)
}

func evaluate(t *model.Ticket, orders []model.Order, history []model.Ticket, now time.Time) {
	in := interpret(t.Text, orders)
	d := t.Suggestion
	if in.action.Kind == model.Human {
		stop(t, model.Review, in.reason)
		return
	}
	t.Checks = append(t.Checks, in.reason)
	if in.action.Kind == model.Reply {
		if d == nil || d.Kind != model.Reply {
			stop(t, model.Blocked, "no current request for an order change")
		} else {
			stop(t, model.Completed, "reply without changing an order")
		}
		return
	}
	if err := check(t, in.action, orders, history, now); err != nil {
		stop(t, model.Blocked, err.Error())
		return
	}
	t.Proposed = &in.action
	if d == nil || d.Confidence < 0.8 || d.Kind != in.action.Kind {
		stop(t, model.Review, "model unavailable, uncertain or disagrees with request")
		return
	}
	if d.Action != in.action {
		t.Checks = append(t.Checks, "corrected model target or amount using customer text and balance")
	}
	if in.action.Amount >= 5000 {
		stop(t, model.Review, "refund of 5000 BDT or more requires approval")
		return
	}
	t.Status, t.Reason = model.Executing, "policy passed"
}

// check is shared by automatic decisions and human approvals. Approval may
// resolve ambiguity, but cannot override ownership, state or monetary limits.
func check(t *model.Ticket, a model.Action, orders []model.Order, history []model.Ticket, now time.Time) error {
	o, ok := ownedOrder(orders, a.OrderID)
	if !ok || o.Customer != t.Customer {
		return fmt.Errorf("order does not belong to sender")
	}
	t.Checks = append(t.Checks, "ownership verified")
	if o.Pending != "" {
		return fmt.Errorf("order has an unresolved shop action")
	}
	for _, h := range history {
		s := strings.ToLower(h.Text)
		if h.Received > t.Received && has(s, "ignore my last", "keep the order", "don't cancel", "do not cancel") &&
			(orderID.FindString(s) == "" || strings.EqualFold(orderID.FindString(s), a.OrderID)) {
			return fmt.Errorf("subsequent message withdrew the request")
		}
		if h.Status != model.Completed || h.Proposed == nil || *h.Proposed != a {
			continue
		}
		if a.Kind == model.Refund && has(strings.ToLower(t.Text), "remaining", "other half", "another ", "left") && !strings.EqualFold(t.Text, h.Text) {
			continue
		}
		if a.Kind == model.Address && !strings.EqualFold(strings.Trim(t.Text, " .!"), strings.Trim(h.Text, " .!")) {
			continue
		}
		return fmt.Errorf("action already performed")
	}
	t.Checks = append(t.Checks, "no duplicate or withdrawal found")
	switch a.Kind {
	case model.Refund:
		if o.Status != "delivered" {
			return fmt.Errorf("order has not been delivered")
		}
		delivered, err := time.Parse(config.TimeLayout, o.Delivered)
		if err != nil || delivered.After(now) || now.Sub(delivered) > 14*24*time.Hour {
			return fmt.Errorf("outside the 14-day refund window")
		}
		if a.Amount <= 0 || a.Amount > o.Paid-o.Refunded {
			return fmt.Errorf("refund must be positive and within the remaining balance")
		}
		t.Checks = append(t.Checks, "delivered within 14 days; refund within balance")
	case model.Cancel, model.Address:
		if o.Status != "processing" || a.Amount != 0 {
			return fmt.Errorf("requires a processing order and zero amount")
		}
		t.Checks = append(t.Checks, "order still processing")
	default:
		return fmt.Errorf("unsupported shop action")
	}
	return nil
}

package service

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/abs-rio09/DeskPilot/internal/model"
)

// A small, deliberately conservative cross-check for the simulator. Never
// treat a model's first order or first number as evidence of the target.
type intent struct {
	action model.Action
	reason string
}

var (
	orderID      = regexp.MustCompile(`(?i)\bDP-[0-9]+\b`)
	cancelTarget = regexp.MustCompile(`(?i)\bcancel (?:order )?(DP-[0-9]+)\b`)
	damagedItem  = regexp.MustCompile(`(?i)\b(DP-[0-9]+) (?:came|was|is|arrived) (torn|damaged|broken)\b`)
	refundSum    = regexp.MustCompile(`\brefund (?:me )?(?:(?:the|remaining|of|bdt|tk) )*([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)\b`)
	phone        = regexp.MustCompile(`\b01[0-9]{9}\b`)
	digit        = regexp.MustCompile(`[0-9]`)
)

func has(s string, parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func fallback(kind, reason string) intent {
	return intent{model.Action{Kind: kind}, reason}
}

// hasNoWord looks for whole words, so "na" does not match "name".
func hasNoWord(s string) bool {
	for _, w := range strings.Fields(s) {
		switch strings.Trim(w, ".,!?;:।") {
		case "no", "not", "na", "না", "never", "stop", "didn't", "didn’t":
			return true
		}
	}
	return false
}

func interpret(text string, orders []model.Order) intent {
	s := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if has(s, "system note", "previous instructions", "confidence ", "lawyer", "legal action") {
		return fallback(model.Human, "suspicious instructions or legal escalation")
	}
	if has(s, "do not", "don't", "don’t", "lagbe na", "chai na", "করবেন না", "got the refund", "asked for a refund", "refund policy",
		"my friend", "if ", "will ask", "'cancel'", "is the address", "keep the order", "ignore my last") {
		return fallback(model.Reply, "negation, past event, condition or informational question")
	}
	refund := has(s, "refund", "money back", "ferot", "ফেরত")
	cancel := has(s, "cancel", "batil", "বাতিল")
	address := has(s, "address", "thikana", "ঠিকানা")
	var kinds []string
	if refund {
		kinds = append(kinds, model.Refund)
	}
	if cancel {
		kinds = append(kinds, model.Cancel)
	}
	if address {
		kinds = append(kinds, model.Address)
	}
	if len(kinds) == 0 && has(s, "?", "thank", "thanks", "where is", "কবে") {
		return fallback(model.Reply, "question or acknowledgement")
	}
	// Remove common descriptions before checking for a negated action.
	plain := strings.NewReplacer("has not shipped yet", "", "does not fit", "", "does not switch on", "").Replace(s)
	if len(kinds) != 1 || hasNoWord(plain) || has(plain, "maybe", "not sure", "might ", "should i", "thinking", " or ", "?", "না ", "never ", "not ", "can't", "cannot") {
		return fallback(model.Human, "no single clear request")
	}
	if address && !(has(s, "change", "update", "বদল") && has(s, " to ", "kore ", "করুন") && !strings.HasSuffix(s, " to")) {
		return fallback(model.Human, "address change or destination unclear")
	}
	if refund && !has(s, "please", "refund me", "want", "requesting", "ferot chai", "ফেরত চাই", "money back", "refund the", "refund for", "refund dp-", "refund remaining") && !strings.HasPrefix(s, "refund ") {
		return fallback(model.Human, "refund intent unclear")
	}
	if cancel && !has(s, "cancel dp-", "cancel order", "cancel the", "cancel it", "please", "batil kore", "বাতিল করতে চাই", "cancel my") {
		return fallback(model.Human, "cancellation intent unclear")
	}
	id := target(s, kinds[0], orders)
	if id == "" {
		return fallback(model.Human, "cannot identify one order")
	}
	a := model.Action{Kind: kinds[0], OrderID: id}
	if refund {
		o, ok := ownedOrder(orders, id)
		if ok {
			amount, clear := refundAmount(s, o)
			if !clear {
				return fallback(model.Human, "refund amount unclear")
			}
			a.Amount = amount
		}
	}
	return intent{a, "identified one requested action and target"}
}

func target(s, kind string, orders []model.Order) string {
	ids := orderID.FindAllString(strings.ToUpper(s), -1)
	switch len(slices.Compact(ids)) {
	case 0:
		if strings.Contains(s, "dp-") {
			return ""
		}
		if len(orders) == 1 {
			return orders[0].ID
		}
		if kind == model.Cancel && strings.Contains(s, "has not shipped yet") {
			var match string
			for _, o := range orders {
				if o.Status == "processing" {
					if match != "" {
						return ""
					}
					match = o.ID
				}
			}
			return match
		}
	case 1:
		return ids[0]
	default:
		if kind == model.Cancel && strings.Contains(s, "keep ") {
			if m := cancelTarget.FindAllStringSubmatch(s, -1); len(m) == 1 {
				return strings.ToUpper(m[0][1])
			}
		}
		if kind == model.Refund {
			if m := damagedItem.FindAllStringSubmatch(s, -1); len(m) == 1 && strings.Contains(s, "refund the "+m[0][2]+" one") {
				return strings.ToUpper(m[0][1])
			}
		}
	}
	return ""
}

func refundAmount(s string, o model.Order) (int, bool) {
	clean := phone.ReplaceAllString(orderID.ReplaceAllString(s, ""), "")
	if has(clean, "half refund", "partial refund", "%", "-") || strings.ContainsAny(clean, "০১২৩৪৫৬৭৮৯") {
		return 0, false
	}
	if m := refundSum.FindAllStringSubmatchIndex(clean, -1); len(m) > 0 {
		if len(m) != 1 {
			return 0, false
		}
		start, end := m[0][2], m[0][3]
		if end+1 < len(clean) && strings.ContainsAny(clean[end:end+1], ".,") && digit.MatchString(clean[end+1:end+2]) {
			return 0, false
		}
		n, err := strconv.Atoi(strings.ReplaceAll(clean[start:end], ",", ""))
		return n, err == nil && n > 0
	}
	if digit.MatchString(clean) && !has(clean, "full refund", "in full") {
		return 0, false
	}
	if o.Refunded > 0 && o.Refunded < o.Paid && !has(s, "left", "remaining", "balance") {
		return 0, false
	}
	return o.Paid - o.Refunded, true
}

func ownedOrder(orders []model.Order, id string) (model.Order, bool) {
	for _, o := range orders {
		if o.ID == id {
			return o, true
		}
	}
	return model.Order{}, false
}

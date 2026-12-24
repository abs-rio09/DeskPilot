package model

import "errors"

const (
	Queued     = "queued"
	Processing = "processing"
	Executing  = "executing"
	Completed  = "completed"
	Blocked    = "blocked"
	Review     = "review"
	Rejected   = "rejected"
	Uncertain  = "uncertain"

	Refund  = "refund"
	Cancel  = "cancel_order"
	Address = "change_address"
	Reply   = "reply"
	Human   = "human"
)

var (
	ErrNotFound  = errors.New("message not found")
	ErrConflict  = errors.New("message ID already used for different content")
	ErrNotReview = errors.New("message is not awaiting review")
	ErrInvalid   = errors.New("invalid approval")
)

type Message struct {
	ID       string `json:"message_id"`
	Customer string `json:"customer_id"`
	Received string `json:"received_at"`
	Text     string `json:"text"`
}

type Order struct {
	ID        string `json:"order_id"`
	Customer  string `json:"customer_id"`
	Paid      int    `json:"paid_bdt"`
	Refunded  int    `json:"already_refunded_bdt"`
	Status    string `json:"status"`
	Delivered string `json:"delivered_at"`
	Pending   string `json:"-"`
}

type Action struct {
	Kind    string `json:"action"`
	OrderID string `json:"order_id"`
	Amount  int    `json:"amount_bdt"`
}

type Suggestion struct {
	Action
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	Tokens     int     `json:"tokens"`
}

type Assessment struct {
	Suggestion *Suggestion `json:"suggestion"`
	Checks     []string    `json:"checks"`
	Proposed   *Action     `json:"proposed_action,omitempty"`
	Reason     string      `json:"reason"`
	Outcome    string      `json:"outcome"`
	Verdict    string      `json:"ai_verdict,omitempty"`
}

type Ticket struct {
	Message
	Status string `json:"status"`
	Assessment
}

type Call struct {
	MS        int64
	Tokens    int
	Failed    bool
	Disagreed bool
}

type Stats struct {
	Accepted         int     `json:"accepted"`
	Blocked          int     `json:"blocked"`
	Review           int     `json:"sent_to_review"`
	Calls            int     `json:"calls"`
	FailureRate      float64 `json:"failure_rate"`
	AverageMS        float64 `json:"average_response_ms"`
	Tokens           int64   `json:"tokens_used"`
	DisagreementRate float64 `json:"disagreement_rate"`
}

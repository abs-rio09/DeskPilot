package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abs-rio09/DeskPilot/internal/model"
)

type Client struct {
	URL  string
	HTTP *http.Client
}

func (c Client) Decide(ctx context.Context, text string, orders []model.Order) (model.Suggestion, error) {
	var d model.Suggestion
	type item struct {
		ID   string `json:"order_id"`
		Paid int    `json:"paid_bdt"`
	}
	items := make([]item, 0, len(orders))
	for _, o := range orders {
		items = append(items, item{o.ID, o.Paid})
	}
	body, err := json.Marshal(map[string]any{"message": text, "orders": items})
	if err != nil {
		return d, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/v1/decide", bytes.NewReader(body))
	if err != nil {
		return d, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return d, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return d, fmt.Errorf("model returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	if err != nil {
		return d, err
	}
	if len(raw) > 16384 || json.Unmarshal(raw, &d) != nil {
		return model.Suggestion{}, errors.New("malformed model JSON")
	}
	switch d.Kind {
	case model.Reply, model.Refund, model.Cancel, model.Address:
	default:
		return d, errors.New("unknown model action")
	}
	if d.Confidence <= 0 || d.Confidence > 1 || d.Tokens <= 0 || d.Tokens > 1000000 || strings.TrimSpace(d.Reason) == "" ||
		d.Amount < 0 || (d.Kind == model.Refund && d.Amount == 0) || (d.Kind != model.Refund && d.Amount != 0) ||
		(d.Kind != model.Reply && d.OrderID == "") {
		return d, errors.New("inconsistent model fields")
	}
	return d, nil
}

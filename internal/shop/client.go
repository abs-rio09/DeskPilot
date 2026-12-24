// Package shop is the only place that can send an irreversible action.
package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/abs-rio09/DeskPilot/internal/model"
)

type Client struct {
	URL  string
	HTTP *http.Client
}

type entry struct {
	Reference string `json:"reference"`
	model.Action
}

func (c Client) Lookup(ctx context.Context, id string, a model.Action) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/v1/ledger?reference="+url.QueryEscape(id), nil)
	if err != nil {
		return false, err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("ledger HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	if err != nil {
		return false, err
	}
	var entries []entry
	if len(raw) > 16384 || json.Unmarshal(raw, &entries) != nil || entries == nil {
		return false, errors.New("invalid ledger")
	}
	if len(entries) == 0 {
		return false, nil
	}
	if len(entries) != 1 || entries[0] != (entry{id, a}) {
		return false, errors.New("ledger mismatch")
	}
	return true, nil
}

func (c Client) Execute(ctx context.Context, id string, a model.Action) error {
	body, err := json.Marshal(entry{id, a})
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/v1/execute", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, postErr := c.HTTP.Do(req)
		if postErr == nil {
			var ack struct{ Status string }
			err = json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&ack)
			res.Body.Close()
			if res.StatusCode == http.StatusOK && err == nil && ack.Status == "done" {
				return nil
			}
		}
		found, err := c.Lookup(ctx, id, a)
		if err != nil {
			return err
		}
		if found {
			return nil
		}
		// Only the supplied simulator's explicit 504 is final before the
		// ledger read. A disconnected POST may still be in flight.
		if postErr != nil || res.StatusCode != http.StatusGatewayTimeout {
			break
		}
	}
	return errors.New("shop execution could not be confirmed")
}

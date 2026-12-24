package config

import (
	"encoding/json"
	"os"
	"time"

	"github.com/abs-rio09/DeskPilot/internal/model"
)

const TimeLayout = "2006-01-02T15:04:05"

type Fixture struct {
	Meta struct {
		Now string `json:"now"`
	} `json:"meta"`
	Orders []model.Order   `json:"orders"`
	Inbox  []model.Message `json:"inbox"`
}

func Load() (Fixture, time.Time, error) {
	var f Fixture
	b, err := os.ReadFile(Env("INBOX_PATH", "starter/inbox.json"))
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		return f, time.Time{}, err
	}
	now, err := time.Parse(TimeLayout, f.Meta.Now)
	return f, now, err
}

func Env(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

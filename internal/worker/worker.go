package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/abs-rio09/DeskPilot/internal/model"
	"github.com/abs-rio09/DeskPilot/internal/service"
)

// Five synchronous consumers bound the number of outstanding AI calls, including retries.
func Run(ctx context.Context, s *service.Service) {
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				t, err := s.DB.Claim(ctx)
				if err == nil {
					if err = s.Process(ctx, t); err == nil {
						slog.Info("processed message", "id", t.ID)
						continue
					}
				}
				if !errors.Is(err, model.ErrNotFound) && ctx.Err() == nil {
					slog.Error("worker failed", "id", t.ID, "error", err)
					if t.ID != "" {
						if err := s.DB.Requeue(ctx, t.ID); err != nil {
							slog.Error("requeue failed", "id", t.ID, "error", err)
						}
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
			}
		}()
	}
	wg.Wait()
}

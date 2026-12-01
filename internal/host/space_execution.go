package host

import (
	"context"
	"encoding/json"
	"errors"

	"go-bot/internal/hostruntime"
	"go-bot/internal/spaces"
)

func spaceExecutor(store *spaces.Store, native *hostruntime.NativeHost) *spaces.Executor {
	e := &spaces.Executor{Store: store}
	e.Ready = func(ctx context.Context, j spaces.ActionRun) (bool, error) {
		if err := native.PrepareSchedule(ctx, j.SessionID); err != nil {
			return false, err
		}
		runtime, ok := native.Session(j.SessionID)
		if !ok {
			return false, errors.New("Space conversation unavailable")
		}
		activity, err := runtime.Activity()
		return activity.Idle, err
	}
	e.Dispatch = func(ctx context.Context, j spaces.ActionRun) error {
		runtime, ok := native.Session(j.SessionID)
		if !ok {
			return errors.New("Space conversation unavailable")
		}
		if runtime.Factory.ResolveTurnModel != nil {
			if _, err := runtime.Factory.ResolveTurnModel(ctx); err != nil {
				return err
			}
		}
		message, err := json.Marshal(map[string]any{"id": j.ID, "role": "user", "source": map[string]any{"kind": "schedule"}, "content": []map[string]any{{"type": "text", "text": spaces.ActionRunPrompt(j)}}})
		if err != nil {
			return err
		}
		_, err = runtime.SubmitMessage(ctx, message)
		return err
	}
	e.Observe = func(ctx context.Context, j spaces.ActionRun) (bool, bool, error) {
		runtime, ok := native.Session(j.SessionID)
		if !ok {
			return false, false, errors.New("Space conversation unavailable")
		}
		_, ended, normal, err := runtime.MessageTurn(j.ID)
		return ended, normal, err
	}
	e.Cancel = func(ctx context.Context, j spaces.ActionRun) error {
		runtime, ok := native.Session(j.SessionID)
		if !ok {
			return nil
		}
		return runtime.CancelMessage(ctx, j.ID)
	}
	return e
}

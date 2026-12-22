package provider

import (
	"context"
	"errors"
)

var ErrRequestLimit = errors.New("This installation has paused this task or reached its daily request limit. Check request limits in Readiness and operations. Saved records are still available.")

// ConfigureRequestLimits binds the running installation before serving.
// Standalone in-memory fixtures have no installation. Site routing and provider
// authorization still apply separately, including to every retry.
func (c *Client) ConfigureRequestLimits(reserve func(context.Context, string) (bool, error)) {
	c.reserve = reserve
}

func (c *Client) reserveAttempt(ctx context.Context, task string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.reserve == nil {
		return nil
	}
	ok, err := c.reserve(ctx, task)
	if err != nil || !ok {
		return ErrRequestLimit
	}
	return nil
}

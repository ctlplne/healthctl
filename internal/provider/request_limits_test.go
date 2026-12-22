package provider

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestLimitBeforeEveryTransport(t *testing.T) {
	for _, status := range []int{200, 503} {
		c, cfg := newFixtureClient(t)
		attempts, calls := 0, 0
		c.ConfigureRequestLimits(func(ctx context.Context, task string) (bool, error) {
			if task != "interview" {
				t.Fatal(task)
			}
			attempts++
			return attempts == 1, nil
		})
		c.fixtureTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			return response(status, envelope(cfg.Kind, proposal)), nil
		})
		out, meta, err := c.Generate(t.Context(), cfg, "interview", struct{}{}, func([]byte) error { return errors.New("synthetic review") })
		if !errors.Is(err, ErrRequestLimit) || out != nil || calls != 1 || attempts != 2 || meta.Usage.Requests != 1 || meta.Usage.Repairs != 0 || meta.FailureReason != "request_limit" {
			t.Fatalf("status %d, calls %d, attempts %d, usage %+v, err %v", status, calls, attempts, meta.Usage, err)
		}
	}
}

func TestLimitDeniesWithoutContact(t *testing.T) {
	var seen []string
	refuse := func(ctx context.Context, task string) (bool, error) {
		seen = append(seen, task)
		return false, errors.New("synthetic storage unavailable")
	}
	c, cfg := newFixtureClient(t)
	c.ConfigureRequestLimits(refuse)
	c.fixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("request crossed paused boundary")
		return nil, nil
	})
	if err := c.Test(t.Context(), cfg); !errors.Is(err, ErrRequestLimit) {
		t.Fatal(err)
	}
	plan := NewWithChatGPT(func(context.Context, string) (string, error) {
		t.Fatal("unexpected request for account access")
		return "", nil
	})
	plan.ConfigureRequestLimits(refuse)
	if _, _, err := plan.chatGPTRequest(t.Context(), Config{}, &call{task: "assessment"}, &Usage{}); !errors.Is(err, ErrRequestLimit) {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "fictional-key")
	audio := New()
	audio.ConfigureRequestLimits(refuse)
	if _, err := audio.Transcribe(t.Context(), []byte("fictional")); !errors.Is(err, ErrRequestLimit) {
		t.Fatal(err)
	}
	if len(seen) != 3 || seen[0] != "probe" || seen[1] != "assessment" || seen[2] != "transcription" {
		t.Fatal(seen)
	}
}

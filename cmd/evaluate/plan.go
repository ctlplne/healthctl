package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/ctlplne/healthctl/evaluation"
	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/provider"
	"github.com/ctlplne/healthctl/internal/server"
	"github.com/ctlplne/healthctl/internal/store"
)

// One reservation per outbound generation, including a retry or repair.
// Reserve before even resolving the grant. Failed attempts also count.
type planLimit struct {
	mu        sync.Mutex
	remaining int
	stop      context.CancelFunc
}

func (b *planLimit) reserve() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.remaining == 0 {
		b.stop()
		return false
	}
	b.remaining--
	return true
}

func planModel(ctx context.Context, limit *planLimit) (evaluation.Model, func(), error) {
	if os.Getenv("HEALTHCTL_SYNTHETIC_PLAN") != "included-only" || os.Getenv("CLINICAL_PUBLIC_ORIGIN") != "" || os.Getenv("CLINICAL_CLINIC_MODE") != "" || os.Getenv("CLINICAL_DISPLAY_NAME") != "Synthetic lab" || os.Getenv("PGHOST") != "db" {
		return nil, nil, errors.New("use the dedicated synthetic personal project")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("CLINICAL_DATA_KEY"))
	if err != nil {
		return nil, nil, errors.New("installation key unavailable")
	}
	open, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	db, err := store.Open(open, "", key)
	if err != nil {
		return nil, nil, errors.New("synthetic installation unavailable")
	}
	closeDB := func() { db.DB.Close() }
	selected := func(ctx context.Context) provider.Config {
		var raw []byte
		var c provider.Config
		if db.DB.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=1").Scan(&raw) != nil || json.Unmarshal(raw, &c) != nil {
			return provider.Config{}
		}
		return c
	}
	cfg := selected(open)
	plan := server.NewChatGPTIntegration(db)
	client := provider.NewWithChatGPT(func(ctx context.Context, id string) (string, error) {
		if !limit.reserve() || selected(ctx) != cfg || id != cfg.Endpoint {
			limit.stop()
			return "", errors.New("budget exhausted or selection changed")
		}
		return plan.Token(ctx, id)
	})
	client.ConfigureRequestLimits(db.ReserveModelRequest)
	if cfg.Kind != "chatgpt" || client.Validate(cfg) != nil || cfg.Model != os.Getenv("HEALTHCTL_APPROVED_MODEL") {
		closeDB()
		return nil, nil, errors.New("check the Synthetic lab selection and specify the approved exact ChatGPT model")
	}
	start := time.Now()
	if err = client.Test(ctx, cfg); err != nil {
		closeDB()
		var upstream *provider.ChatGPTError
		if errors.As(err, &upstream) {
			fmt.Fprintf(os.Stderr, "Plan probe · HTTP %d · %s · %s\n", upstream.HTTPStatus, upstream.Code, upstream.Error())
		}
		return nil, nil, errors.New("ChatGPT plan probe failed. Check consent, included usage and connection. No fallback attempted")
	}
	fmt.Fprintf(os.Stderr, "ChatGPT nonclinical probe passed · model %s · %d ms\n", cfg.Model, time.Since(start).Milliseconds())
	return meteredPlan{evaluation.Remote{Client: client, Config: cfg}, limit.stop}, closeDB, nil
}

type meteredPlan struct {
	evaluation.Remote
	stop context.CancelFunc
}

func (m meteredPlan) Propose(ctx context.Context, in clinical.Input) (clinical.Proposal, clinical.ModelMeta, error) {
	p, meta, err := m.Remote.Propose(ctx, in)
	u, _ := meta.Settings["usage"].(provider.Usage)
	fmt.Fprintf(os.Stderr, "Plan task %s · requested %s · returned %q · effort %v · attempts %d · input %d · output %d · %d ms · success %t\n", in.Task, m.Config.Model, meta.ReturnedModel, meta.Settings["reasoningEffort"], u.Requests, u.InputTokens, u.OutputTokens, u.DurationMS, err == nil)
	// Don't queue additional cases after provider refusal, authentication,
	// plan limits or an uncertain transport outcome. Keep domain failures.
	var denied *provider.ChatGPTError
	if errors.Is(err, provider.ErrRequestLimit) || errors.As(err, &denied) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		if denied != nil {
			fmt.Fprintf(os.Stderr, "Plan stopped · HTTP %d · %s · %s\n", denied.HTTPStatus, denied.Code, denied.Error())
		}
		m.stop()
	}
	return p, meta, err
}

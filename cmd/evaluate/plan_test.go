package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPlanLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	limit := planLimit{remaining: 4, stop: cancel}
	var passed atomic.Int32
	var g sync.WaitGroup
	for range 20 {
		g.Go(func() {
			if limit.reserve() {
				passed.Add(1)
			}
		})
	}
	g.Wait()
	if passed.Load() != 4 || ctx.Err() == nil {
		t.Fatal("overrun")
	}
}
func TestPlanRejectsOrdinaryInstallation(t *testing.T) {
	t.Setenv("HEALTHCTL_SYNTHETIC_PLAN", "")
	if _, _, err := planModel(t.Context(), nil); err == nil {
		t.Fatal("missing explicit opt-in")
	}
}

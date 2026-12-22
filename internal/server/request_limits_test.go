package server

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/provider"
	"github.com/ctlplne/healthctl/internal/store"
)

func TestRequestLimitsPostgres(t *testing.T) {
	s, db, owner, desk, clinician := clinic(t)
	ctx := t.Context()
	const path = "/api/installation/request-limit"
	setting := func(rev int, limit any) object {
		return object{"task": "assessment", "revision": rev, "limit": limit, "confirm": true, "unset": limit == nil}
	}
	change := func(body object, want int) { t.Helper(); check(t, owner.call("PUT", path, body), want, nil) }
	window := func() store.RequestWindow {
		t.Helper()
		list, err := db.RequestWindows(ctx)
		if err != nil || len(list) != 4 || list[0].Task != "assessment" {
			t.Fatal(err, list)
		}
		return list[0]
	}
	if w := window(); w.Reserved != 0 || w.Review || w.Limit != nil || w.Revision != 1 || w.Resets.Before(time.Now()) {
		t.Fatal(w)
	}
	for _, actor := range []caller{desk, clinician} {
		check(t, actor.call("PUT", path, setting(1, 1)), 403, nil)
	}
	change(object{"task": "assessment", "confirm": true, "revision": 1}, 400)
	change(object{"task": "bogus", "limit": 1, "confirm": true, "revision": 1}, 400)
	change(setting(1, -1), 400)
	change(setting(1, 5), 200)
	change(setting(1, nil), 409)
	// Two logical workers use the same database without a process lock.
	var allowed, failures atomic.Int32
	var work sync.WaitGroup
	for range 24 {
		work.Go(func() {
			ok, err := db.ReserveModelRequest(ctx, "assessment")
			if err != nil {
				failures.Add(1)
			} else if ok {
				allowed.Add(1)
			}
		})
	}
	work.Wait()
	if allowed.Load() != 5 || failures.Load() != 0 || window().Reserved != 5 {
		t.Fatal("reservations", allowed.Load(), failures.Load())
	}
	reserve := func(task string, want bool) {
		t.Helper()
		ok, err := db.ReserveModelRequest(ctx, task)
		if err != nil || ok != want {
			t.Fatal(task, ok, want, err)
		}
	}
	reserve("interview", true)
	reserve("unknown", false)
	change(setting(2, 0), 200)
	reserve("assessment", false)
	change(setting(3, 6), 200)
	reserve("assessment", true)
	reserve("assessment", false)
	if w := window(); w.Revision != 4 || w.Reserved != 6 || w.ChangedAt == nil {
		t.Fatal(w)
	}
	if _, err := db.DB.Exec("UPDATE model_request_limits SET period=period-1 WHERE task='assessment'"); err != nil {
		t.Fatal(err)
	}
	if window().Reserved != 0 {
		t.Fatal("old day retained")
	}
	reserve("assessment", true)
	change(setting(4, nil), 200)
	if w := window(); w.Limit != nil || w.Reserved != 1 {
		t.Fatal("removing a cap must retain reservations", w)
	}
	change(setting(5, 2), 200)
	s.recordEncounterUsage(ctx, 1, "", provider.Config{Kind: "compatible", Model: "private-fixture"}, provider.Metadata{Usage: provider.Usage{Requests: 2, Retries: 1, Repairs: 1, DurationMS: 1800}}, errors.New("synthetic failed repair"), nil, "assessment")
	var snapshot struct {
		Windows      []store.RequestWindow
		TaskActivity []taskObservation
		CanSetLimits bool
	}
	check(t, owner.call("GET", "/api/installation/operations", nil), 200, &snapshot)
	if len(snapshot.Windows) != 4 || !snapshot.CanSetLimits || len(snapshot.TaskActivity) != 1 {
		t.Fatal(snapshot)
	}
	obs := snapshot.TaskActivity[0]
	if obs.Task != "assessment" || obs.Failures != 1 || obs.Repairs != 1 || obs.Requests != 2 || obs.Median != 1800 || obs.Price != nil || obs.Incomplete != 1 {
		t.Fatal(obs)
	}
	if err := db.MarkRestore(ctx); err != nil {
		t.Fatal(err)
	}
	if pending, err := db.CheckRestore(ctx); err != nil || !pending {
		t.Fatal(err)
	}
	reserve("assessment", false)
	if w := window(); !w.Review || w.Revision != 7 || w.Reserved != 1 {
		t.Fatal(w)
	}
	if err := db.CompleteReview(ctx); err != nil {
		t.Fatal(err)
	}
	reserve("assessment", false)
	owner = signIn(t, s.Handler(), "synthetic-owner", "A synthetic owner password!", "owner")
	change(setting(6, 2), 409)
	change(setting(7, 1), 200)
	reserve("assessment", false)
	if window().Review {
		t.Fatal("review not saved")
	}
	var n int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE event LIKE 'access request_limit assessment %'").Scan(&n); err != nil || n != 6 {
		t.Fatal(n, err)
	}
}

package gateway

import (
	"context"
	"errors"
	"testing"
)

type fakePlatform struct {
	name     string
	startErr error
	started  bool
	stopped  bool
	stops    int
	events   *[]string
}

func (f *fakePlatform) Name() string { return f.name }

func (f *fakePlatform) Start(ctx context.Context) error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started = true
	*f.events = append(*f.events, "start:"+f.name)
	return nil
}

func (f *fakePlatform) Stop() {
	f.stopped = true
	f.stops++
	*f.events = append(*f.events, "stop:"+f.name)
}

func TestStartRollsBackStartedPlatformsOnFailure(t *testing.T) {
	events := []string{}
	first := &fakePlatform{name: "first", events: &events}
	second := &fakePlatform{name: "second", events: &events}
	failing := &fakePlatform{name: "failing", startErr: errors.New("boom"), events: &events}
	never := &fakePlatform{name: "never", events: &events}
	g := &Gateway{platforms: []Platform{first, second, failing, never}}

	err := g.Start(context.Background())
	if err == nil || err.Error() != "boom" {
		t.Fatalf("Start error = %v, want boom", err)
	}
	if !first.stopped || !second.stopped {
		t.Fatalf("started platforms not rolled back: first=%v second=%v", first.stopped, second.stopped)
	}
	if never.started || never.stopped {
		t.Fatalf("platform after the failure was touched: started=%v stopped=%v", never.started, never.stopped)
	}
	// Rollback must stop in reverse start order.
	want := []string{"start:first", "start:second", "stop:second", "stop:first"}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events = %v, want %v", events, want)
		}
	}
}

func TestStartSuccessStopsNothing(t *testing.T) {
	events := []string{}
	a := &fakePlatform{name: "a", events: &events}
	b := &fakePlatform{name: "b", events: &events}
	g := &Gateway{platforms: []Platform{a, b}}
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Start error = %v", err)
	}
	if a.stopped || b.stopped {
		t.Fatalf("successful Start stopped a platform: a=%v b=%v", a.stopped, b.stopped)
	}
}

func TestStartFirstPlatformFailureStopsNothing(t *testing.T) {
	events := []string{}
	failing := &fakePlatform{name: "failing", startErr: errors.New("boom"), events: &events}
	other := &fakePlatform{name: "other", events: &events}
	g := &Gateway{platforms: []Platform{failing, other}}
	if err := g.Start(context.Background()); err == nil {
		t.Fatal("Start with failing first platform returned nil error")
	}
	if other.started || other.stopped || failing.stopped {
		t.Fatalf("no platform should be started or stopped: other.started=%v other.stopped=%v failing.stopped=%v",
			other.started, other.stopped, failing.stopped)
	}
}

func TestStopBeforeStartStopsNothing(t *testing.T) {
	events := []string{}
	a := &fakePlatform{name: "a", events: &events}
	g := &Gateway{platforms: []Platform{a}}
	g.Stop()
	if a.stops != 0 || len(events) != 0 {
		t.Fatalf("Stop before Start stopped a platform: stops=%d events=%v", a.stops, events)
	}
}

func TestStopAfterFailedStartDoesNotStopAgain(t *testing.T) {
	events := []string{}
	first := &fakePlatform{name: "first", events: &events}
	failing := &fakePlatform{name: "failing", startErr: errors.New("boom"), events: &events}
	g := &Gateway{platforms: []Platform{first, failing}}
	if err := g.Start(context.Background()); err == nil {
		t.Fatal("Start returned nil error")
	}
	if first.stops != 1 {
		t.Fatalf("rollback stops = %d, want 1", first.stops)
	}
	g.Stop()
	if first.stops != 1 || failing.stops != 0 {
		t.Fatalf("Stop after failed Start re-stopped platforms: first=%d failing=%d", first.stops, failing.stops)
	}
}

func TestStopAfterSuccessStopsEachOnceAndSecondStopIsNoOp(t *testing.T) {
	events := []string{}
	a := &fakePlatform{name: "a", events: &events}
	b := &fakePlatform{name: "b", events: &events}
	g := &Gateway{platforms: []Platform{a, b}}
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Start error = %v", err)
	}
	g.Stop()
	g.Stop()
	if a.stops != 1 || b.stops != 1 {
		t.Fatalf("stops = a:%d b:%d, want 1 each", a.stops, b.stops)
	}
}

func TestSecondStartDoesNotRestartPlatforms(t *testing.T) {
	events := []string{}
	a := &fakePlatform{name: "a", events: &events}
	g := &Gateway{platforms: []Platform{a}}
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("first Start error = %v", err)
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("second Start error = %v", err)
	}
	starts := 0
	for _, e := range events {
		if e == "start:a" {
			starts++
		}
	}
	if starts != 1 {
		t.Fatalf("platform started %d times, want 1 (events=%v)", starts, events)
	}
	g.Stop()
	if a.stops != 1 {
		t.Fatalf("stops = %d, want 1", a.stops)
	}
}

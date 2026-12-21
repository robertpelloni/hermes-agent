package scheduler

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"30m", 30 * time.Minute},
		{"2h", 2 * time.Hour},
		{"1d", 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"1w", 7 * 24 * time.Hour},
		{"2w", 14 * 24 * time.Hour},
		{"5s", 5 * time.Second},
		{"90m", 90 * time.Minute},
	}
	for _, tt := range tests {
		got, err := parseDuration(tt.input)
		if err != nil {
			t.Errorf("parseDuration(%q) unexpected error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseDuration(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestParseTimeInvalidBounds(t *testing.T) {
	for _, s := range []string{"24:00", "25:99", "9:60", "-1:00", "9:-1"} {
		if _, _, err := parseTime(s); err == nil {
			t.Errorf("parseTime(%q) expected error", s)
		}
	}
	if h, m, err := parseTime("23:59"); err != nil || h != 23 || m != 59 {
		t.Errorf("parseTime(23:59) = %d,%d,%v, want 23,59,nil", h, m, err)
	}
	for _, s := range []string{"every monday 25:00", "every monday 9:99"} {
		if _, _, _, err := parseSchedule(s); err == nil {
			t.Errorf("parseSchedule(%q) expected error", s)
		}
	}
}

func TestParseDurationInvalid(t *testing.T) {
	invalid := []string{"", "abc", "xyz", "1.5d", "-1h", "0d", "-2d", "0w", "-1w", "10000000000d", "10000000000w"}
	for _, s := range invalid {
		_, err := parseDuration(s)
		if err == nil {
			t.Errorf("parseDuration(%q) expected error", s)
		}
	}
}

func TestParseHourOnly(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"9am", 9},
		{"12pm", 12},
		{"12am", 0},
		{"1pm", 13},
		{"11PM", 23},
		{"6AM", 6},
	}
	for _, tt := range tests {
		got, err := parseHourOnly(tt.input)
		if err != nil {
			t.Errorf("parseHourOnly(%q) unexpected error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseHourOnly(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestParseHourOnlyInvalid(t *testing.T) {
	invalid := []string{"", "abc", "25pm", "13am", "-1pm"}
	for _, s := range invalid {
		_, err := parseHourOnly(s)
		if err == nil {
			t.Errorf("parseHourOnly(%q) expected error", s)
		}
	}
}

func TestParseWeekday(t *testing.T) {
	d, ok := parseWeekday("monday")
	if !ok || d != time.Monday {
		t.Errorf("expected Monday, got %v", d)
	}
	d, ok = parseWeekday("sun")
	if !ok || d != time.Sunday {
		t.Errorf("expected Sunday, got %v", d)
	}
	d, ok = parseWeekday("INVALID")
	if ok {
		t.Errorf("expected false for invalid weekday")
	}
}

func TestParseScheduleDuration(t *testing.T) {
	now := time.Now().UTC()

	// Duration schedule "30m"
	next, interval, oneShot, err := parseSchedule("30m")
	if err != nil {
		t.Fatalf("parseSchedule('30m') error: %v", err)
	}
	if next.Before(now.Add(25*time.Minute)) || next.After(now.Add(35*time.Minute)) {
		t.Errorf("next run out of range: %v (now: %v)", next, now)
	}
	if interval != 30*time.Minute {
		t.Errorf("interval = %v, want 30m", interval)
	}
	if oneShot != (time.Time{}) {
		t.Error("expected oneShot zero for repeating schedule")
	}
}

func TestParseScheduleEveryDuration(t *testing.T) {
	now := time.Now().UTC()

	// "every 2h"
	next, interval, oneShot, err := parseSchedule("every 2h")
	if err != nil {
		t.Fatalf("parseSchedule('every 2h') error: %v", err)
	}
	if next.Before(now.Add(1*time.Hour + 50*time.Minute)) || next.After(now.Add(2*time.Hour+10*time.Minute)) {
		t.Errorf("next run out of range: %v (now: %v)", next, now)
	}
	if interval != 2*time.Hour {
		t.Errorf("interval = %v, want 2h", interval)
	}
	if oneShot != (time.Time{}) {
		t.Error("expected oneShot zero for repeating schedule")
	}
}

func TestParseScheduleOneShot(t *testing.T) {
	// ISO timestamp (past — should return immediately)
	next, interval, oneShot, err := parseSchedule("2025-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("parseSchedule(ISO) error: %v", err)
	}
	// Past time — next should be near now
	if next.IsZero() {
		t.Error("next should not be zero")
	}
	if interval != 0 {
		t.Errorf("expected zero interval for one-shot, got %v", interval)
	}
	if oneShot.IsZero() {
		t.Error("oneShot should be set")
	}

	// ISO timestamp (future)
	future := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	next, interval, oneShot, err = parseSchedule(future)
	if err != nil {
		t.Fatalf("parseSchedule(future ISO) error: %v", err)
	}
	if next.Before(time.Now().UTC()) {
		t.Error("next should be in the future")
	}
	if interval != 0 {
		t.Errorf("expected zero interval for one-shot, got %v", interval)
	}
	if oneShot.IsZero() {
		t.Error("oneShot should be set")
	}
}

func TestParseScheduleInvalid(t *testing.T) {
	invalid := []string{"", "banana", "next tuesday", "every"}
	for _, s := range invalid {
		_, _, _, err := parseSchedule(s)
		if err == nil {
			t.Errorf("parseSchedule(%q) expected error", s)
		}
	}
}

func TestComputeNextWeekdayTime(t *testing.T) {
	// On Monday 00:00, compute next Monday 9am — same day, future time
	monday := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	next := computeNextWeekdayTime(monday, time.Monday, 9, 0)
	if next.Weekday() != time.Monday || next.Hour() != 9 {
		t.Errorf("expected Monday 9am, got %v", next)
	}
	// Should be same day (9am hasn't passed yet), not next week
	if next.Day() != monday.Day() {
		t.Errorf("expected same day (time hasn't passed), got day %d vs %d", next.Day(), monday.Day())
	}

	// On Monday 10am, compute next Monday 9am (time already passed — should be next week)
	monday10am := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	next = computeNextWeekdayTime(monday10am, time.Monday, 9, 0)
	if next.Weekday() != time.Monday || next.Hour() != 9 {
		t.Errorf("expected Monday 9am, got %v", next)
	}
	if next.Day()-monday10am.Day() != 7 {
		t.Errorf("expected 7 days later, got %d days", next.Day()-monday10am.Day())
	}
}

func TestHumanDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "30s"},
		{5 * time.Minute, "5m"},
		{90 * time.Second, "1m 30s"},
		{2 * time.Hour, "2h"},
		{2*time.Hour + 30*time.Minute, "2h 30m"},
		{24 * time.Hour, "1d"},
		{3*24*time.Hour + 12*time.Hour, "3d 12h"},
		{7 * 24 * time.Hour, "7d"},
	}
	for _, tt := range tests {
		got := humanDuration(tt.d)
		if got != tt.want {
			t.Errorf("humanDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestAddJob(t *testing.T) {
	s := New()
	err := s.AddJob(&Job{
		Name:     "test-job",
		Schedule: "1h",
		Handler:  func() {},
	})
	if err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	jobs := s.ListJobs()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Name != "test-job" {
		t.Errorf("expected job name 'test-job', got %q", jobs[0].Name)
	}
	if jobs[0].NextRun.IsZero() {
		t.Error("NextRun should be set")
	}
}

func TestAddJobDuplicate(t *testing.T) {
	s := New()
	s.AddJob(&Job{Name: "dup", Schedule: "1h", Handler: func() {}})
	err := s.AddJob(&Job{Name: "dup", Schedule: "1h", Handler: func() {}})
	if err == nil {
		t.Fatal("expected error for duplicate job")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected 'already exists' error, got: %v", err)
	}
}

func TestAddJobInvalidSchedule(t *testing.T) {
	s := New()
	err := s.AddJob(&Job{Name: "bad", Schedule: "xyz", Handler: func() {}})
	if err == nil {
		t.Fatal("expected error for invalid schedule")
	}
}

func TestRemoveJob(t *testing.T) {
	s := New()
	s.AddJob(&Job{Name: "rm-me", Schedule: "1h", Handler: func() {}})
	if len(s.ListJobs()) != 1 {
		t.Fatal("expected 1 job")
	}
	err := s.RemoveJob("rm-me")
	if err != nil {
		t.Fatalf("RemoveJob error: %v", err)
	}
	if len(s.ListJobs()) != 0 {
		t.Fatal("expected 0 jobs after removal")
	}
}

func TestRemoveJobNonExistent(t *testing.T) {
	s := New()
	err := s.RemoveJob("not-found")
	if err == nil {
		t.Fatal("expected error for non-existent job")
	}
}

func TestPauseResumeJob(t *testing.T) {
	s := New()
	s.AddJob(&Job{Name: "toggle", Schedule: "1h", Handler: func() {}})

	// Pause
	err := s.PauseJob("toggle")
	if err != nil {
		t.Fatalf("PauseJob error: %v", err)
	}
	jobs := s.ListJobs()
	if len(jobs) != 1 || !jobs[0].Paused {
		t.Error("expected job to be paused")
	}

	// Resume
	err = s.ResumeJob("toggle")
	if err != nil {
		t.Fatalf("ResumeJob error: %v", err)
	}
	jobs = s.ListJobs()
	if len(jobs) != 1 || jobs[0].Paused {
		t.Error("expected job to be resumed")
	}
}

func TestPauseNonExistent(t *testing.T) {
	s := New()
	err := s.PauseJob("no-such-job")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestResumeNonExistent(t *testing.T) {
	s := New()
	err := s.ResumeJob("no-such-job")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestJobExecution(t *testing.T) {
	s := NewWithTick(100 * time.Millisecond)
	var callCount atomic.Int32
	done := make(chan struct{})

	err := s.AddJob(&Job{
		Name:     "counter",
		Schedule: "500ms",
		Handler: func() {
			if callCount.Add(1) >= 2 {
				close(done)
			}
		},
	})
	if err != nil {
		t.Fatalf("AddJob error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)

	select {
	case <-done:
		// Success — job ran at least twice
	case <-time.After(3 * time.Second):
		t.Fatalf("job did not run enough times (count=%d)", callCount.Load())
	}

	s.Stop()
}

func TestOneShotJobExecution(t *testing.T) {
	s := NewWithTick(50 * time.Millisecond)
	var called atomic.Bool

	err := s.AddJob(&Job{
		Name:     "one-shot",
		Schedule: time.Now().UTC().Add(100*time.Millisecond).Format(time.RFC3339),
		Handler: func() {
			called.Store(true)
		},
	})
	if err != nil {
		t.Fatalf("AddJob error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)

	time.Sleep(1 * time.Second)

	if !called.Load() {
		t.Fatal("one-shot job was not called")
	}

	// Should be removed after execution
	jobs := s.ListJobs()
	if len(jobs) != 0 {
		t.Errorf("one-shot job should be removed after execution, found %d jobs", len(jobs))
	}

	s.Stop()
}

func TestJobPanicRecovery(t *testing.T) {
	s := NewWithTick(100 * time.Millisecond)

	err := s.AddJob(&Job{
		Name:     "panic-job",
		Schedule: "200ms",
		Handler: func() {
			panic("intentional panic")
		},
	})
	if err != nil {
		t.Fatalf("AddJob error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)

	// Wait for the job to trigger and "panic"
	time.Sleep(1 * time.Second)

	// Scheduler should still be running (panic recovered)
	// Check run history
	history := s.RunHistory()
	found := false
	for _, r := range history {
		if r.JobName == "panic-job" {
			found = true
			if r.Success {
				t.Error("expected panic job to be marked as failed")
			}
			if r.Error == "" {
				t.Error("expected error message for panic")
			}
			break
		}
	}
	if !found {
		t.Error("panic-job not found in run history")
	}

	s.Stop()
}

func TestStartStop(t *testing.T) {
	s := New()
	ctx, cancel := context.WithCancel(context.Background())

	s.Start(ctx)
	// Starting twice should be safe
	s.Start(ctx)

	s.Stop()
	// Stopping twice should be safe
	s.Stop()
	cancel()
}

func TestFormatJobInfo(t *testing.T) {
	j := &Job{
		Name:     "test",
		Schedule: "1h",
		NextRun:  time.Now().UTC().Add(time.Hour),
		Interval: time.Hour,
	}
	info := NextRunInterval(j)
	if !strings.Contains(info, "every") {
		t.Errorf("expected 'every' in info, got: %s", info)
	}
	if !strings.Contains(info, "1h") {
		t.Errorf("expected '1h' in info, got: %s", info)
	}

	// Paused
	j.Paused = true
	info = NextRunInterval(j)
	if !strings.Contains(info, "paused") {
		t.Errorf("expected 'paused' in info, got: %s", info)
	}

	// One-shot
	j.Paused = false
	j.OneShot = time.Now().UTC().Add(2 * time.Hour)
	j.Interval = 0
	info = NextRunInterval(j)
	if !strings.Contains(info, "one-shot") {
		t.Errorf("expected 'one-shot' in info, got: %s", info)
	}
}

func TestRunHistory(t *testing.T) {
	s := NewWithTick(100 * time.Millisecond)

	s.AddJob(&Job{
		Name:     "hist",
		Schedule: "200ms",
		Handler:  func() {},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)

	time.Sleep(1 * time.Second)
	s.Stop()

	history := s.RunHistory()
	if len(history) == 0 {
		t.Fatal("expected at least 1 run in history")
	}
	found := false
	for _, r := range history {
		if r.JobName == "hist" {
			found = true
			if !r.Success {
				t.Error("expected success")
			}
			if r.StartedAt.IsZero() {
				t.Error("expected StartedAt to be set")
			}
			break
		}
	}
	if !found {
		t.Error("job not found in history")
	}
}

func TestSlowJobNotRedispatchWhileRunning(t *testing.T) {
	s := NewWithTick(10 * time.Millisecond)
	var starts atomic.Int32
	release := make(chan struct{})
	err := s.AddJob(&Job{
		Name:     "slow",
		Schedule: "50ms",
		Handler: func() {
			starts.Add(1)
			<-release
		},
	})
	if err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	defer s.Stop()

	// Wait for the first dispatch, then let many ticks pass while
	// the handler is still blocked. Before the fix, every tick
	// dispatched the same job again because NextRun stayed past.
	deadline := time.Now().Add(2 * time.Second)
	for starts.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if starts.Load() == 0 {
		t.Fatal("slow job never started")
	}
	time.Sleep(200 * time.Millisecond)
	if got := starts.Load(); got != 1 {
		t.Fatalf("expected 1 concurrent start while handler blocked, got %d", got)
	}
	close(release)
}

func TestAddJobRejectsNilAndNilHandler(t *testing.T) {
	s := New()
	if err := s.AddJob(nil); err == nil {
		t.Error("expected error for nil job")
	}
	if err := s.AddJob(&Job{Name: "no-handler", Schedule: "1h"}); err == nil {
		t.Error("expected error for nil handler")
	}
}

func TestAddJobCopiesCallerJob(t *testing.T) {
	s := New()
	caller := &Job{Name: "copy-in", Schedule: "1h", Handler: func() {}}
	if err := s.AddJob(caller); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	// Mutating the caller's handle after registration must not
	// rewrite the stored job.
	caller.Paused = true
	caller.NextRun = time.Time{}
	jobs := s.ListJobs()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Paused {
		t.Error("stored job Paused changed via caller handle")
	}
	if jobs[0].NextRun.IsZero() {
		t.Error("stored job NextRun cleared via caller handle")
	}
}

func TestListJobsReturnsCopies(t *testing.T) {
	s := New()
	if err := s.AddJob(&Job{Name: "copy-out", Schedule: "1h", Handler: func() {}}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	first := s.ListJobs()
	if len(first) != 1 {
		t.Fatalf("expected 1 job, got %d", len(first))
	}
	first[0].Paused = true
	first[0].NextRun = time.Time{}
	second := s.ListJobs()
	if len(second) != 1 {
		t.Fatalf("expected 1 job, got %d", len(second))
	}
	if second[0].Paused {
		t.Error("stored job Paused changed via ListJobs handle")
	}
	if second[0].NextRun.IsZero() {
		t.Error("stored job NextRun cleared via ListJobs handle")
	}
}

func TestSchedulerRestartsAfterContextCancel(t *testing.T) {
	s := NewWithTick(10 * time.Millisecond)
	var calls atomic.Int32
	if err := s.AddJob(&Job{
		Name:     "restartable",
		Schedule: "50ms",
		Handler:  func() { calls.Add(1) },
	}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	cancel()

	// Wait for the first loop to notice the cancellation and
	// clear its running flag. Before the fix it never did, so
	// the second Start below was a no-op and the job never ran.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if !running {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.mu.Lock()
	stillRunning := s.running
	s.mu.Unlock()
	if stillRunning {
		t.Fatal("running flag still set after context cancellation")
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	s.Start(ctx2)
	defer s.Stop()

	deadline = time.Now().Add(2 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("job did not run after scheduler restart")
	}
}

func TestSchedulerRestartAfterStopRunsAgain(t *testing.T) {
	s := NewWithTick(10 * time.Millisecond)
	var calls atomic.Int32
	if err := s.AddJob(&Job{
		Name:     "stop-start",
		Schedule: "50ms",
		Handler:  func() { calls.Add(1) },
	}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	s.Stop()

	// Let the stopped loop exit, then start again: the old loop
	// must not clear the new loop's running flag, and the new
	// loop must actually tick.
	time.Sleep(100 * time.Millisecond)
	s.Start(ctx)
	defer s.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("job did not run after Stop/Start cycle")
	}
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if !running {
		t.Error("running flag cleared by the replaced loop")
	}
}

func TestReusedListHandleReRegisteredStaysIsolated(t *testing.T) {
	s := New()
	if err := s.AddJob(&Job{Name: "reuse", Schedule: "1h", Handler: func() {}}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	handle := s.ListJobs()[0]
	if err := s.RemoveJob("reuse"); err != nil {
		t.Fatalf("RemoveJob error: %v", err)
	}
	// Store the fetched handle again under its own name, then
	// mutate that handle: the stored copy must stay isolated.
	if err := s.AddJob(handle); err != nil {
		t.Fatalf("AddJob(reused handle) error: %v", err)
	}
	handle.Paused = true
	jobs := s.ListJobs()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Paused {
		t.Error("stored job Paused changed via reused ListJobs handle")
	}
}

func TestAddJobRejectsEmptyAndBlankName(t *testing.T) {
	s := New()
	for _, name := range []string{"", "   ", "\t\n"} {
		if err := s.AddJob(&Job{Name: name, Schedule: "1h", Handler: func() {}}); err == nil {
			t.Errorf("AddJob with name %q: expected error, got nil", name)
		}
	}
	if got := len(s.ListJobs()); got != 0 {
		t.Fatalf("expected 0 jobs after rejected adds, got %d", got)
	}
}

func TestAddJobTrimsNameAndPreservesPaused(t *testing.T) {
	s := New()
	if err := s.AddJob(&Job{Name: "  paused-job  ", Schedule: "1h", Handler: func() {}, Paused: true}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	jobs := s.ListJobs()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Name != "paused-job" {
		t.Fatalf("stored name = %q, want trimmed %q", jobs[0].Name, "paused-job")
	}
	if !jobs[0].Paused {
		t.Fatal("job added with Paused=true was stored unpaused")
	}
	// Trimmed lookups resolve the stored job.
	if err := s.ResumeJob(" paused-job "); err != nil {
		t.Fatalf("ResumeJob with padded name error: %v", err)
	}
	if err := s.PauseJob("paused-job"); err != nil {
		t.Fatalf("PauseJob error: %v", err)
	}
	if err := s.RemoveJob("  paused-job"); err != nil {
		t.Fatalf("RemoveJob with padded name error: %v", err)
	}
	if got := len(s.ListJobs()); got != 0 {
		t.Fatalf("expected 0 jobs after remove, got %d", got)
	}
	// A padded duplicate of an existing name is still a duplicate.
	if err := s.AddJob(&Job{Name: "dup2", Schedule: "1h", Handler: func() {}}); err != nil {
		t.Fatalf("AddJob error: %v", err)
	}
	if err := s.AddJob(&Job{Name: " dup2 ", Schedule: "1h", Handler: func() {}}); err == nil {
		t.Fatal("expected duplicate error for padded name")
	}
}

func TestNewWithTickNonPositiveUsesDefault(t *testing.T) {
	for _, tick := range []time.Duration{0, -time.Second} {
		if got := NewWithTick(tick).tick; got != defaultTick {
			t.Errorf("NewWithTick(%v).tick = %v, want default %v", tick, got, defaultTick)
		}
	}
	if got := NewWithTick(10 * time.Millisecond).tick; got != 10*time.Millisecond {
		t.Errorf("NewWithTick(10ms).tick = %v, want 10ms", got)
	}
	if got := New().tick; got != defaultTick {
		t.Errorf("New().tick = %v, want default %v", got, defaultTick)
	}
}

func TestSchedulerNonPositiveTickDoesNotPanicOnStart(t *testing.T) {
	// A scheduler whose tick was left non-positive (zero value or a
	// bad constructor argument before the fallback existed) must
	// still start: time.NewTicker panics on such durations inside
	// the run-loop goroutine, which crashes the whole process, so
	// this test fails by crashing the test binary on the old code.
	s := NewWithTick(0)
	s.tick = 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	s.Stop()
}

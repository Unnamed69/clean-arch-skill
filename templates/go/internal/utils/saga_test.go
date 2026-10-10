package utils_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"example.com/app/internal/utils"
)

func noPause() utils.RetryPolicy {
	return utils.RetryPolicy{Delays: []time.Duration{0, 0}}
}

// callLog records every action and compensation call, in order.
type callLog struct {
	calls []string
}

func (l *callLog) ok(label string) func(context.Context) error {
	return func(context.Context) error {
		l.calls = append(l.calls, label)
		return nil
	}
}

// failing fails its first `failures` calls (every call when failures < 0).
func (l *callLog) failing(label string, failures int) func(context.Context) error {
	failed := 0
	return func(context.Context) error {
		l.calls = append(l.calls, label)
		if failures < 0 || failed < failures {
			failed++
			return fmt.Errorf("%s failed", label)
		}
		return nil
	}
}

func (l *callLog) compensatable(name string, action func(context.Context) error) utils.SagaStep {
	if action == nil {
		action = l.ok(name)
	}
	return utils.SagaStep{Name: name, Kind: utils.SagaKindCompensatable, Action: action, Compensation: l.ok("undo " + name)}
}

func run(t *testing.T, runner *utils.SagaRunner, steps []utils.SagaStep) utils.SagaOutcome {
	t.Helper()
	outcome, err := runner.Run(context.Background(), "work:1", steps)
	if err != nil {
		t.Fatalf("unexpected shape error: %v", err)
	}
	return outcome
}

func statuses(outcome utils.SagaOutcome) []utils.SagaStepStatus {
	out := make([]utils.SagaStepStatus, len(outcome.Steps))
	for i, s := range outcome.Steps {
		out[i] = s.Status
	}
	return out
}

func expectCalls(t *testing.T, log *callLog, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(log.calls, want) {
		t.Errorf("calls = %q, want %q", log.calls, want)
	}
}

func expectStatuses(t *testing.T, outcome utils.SagaOutcome, want ...utils.SagaStepStatus) {
	t.Helper()
	if got := statuses(outcome); !reflect.DeepEqual(got, want) {
		t.Errorf("step statuses = %q, want %q", got, want)
	}
}

func TestSagaRunner_runsEveryStepInOrderAndCompletes(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(noPause()), []utils.SagaStep{
		log.compensatable("a", nil),
		{Name: "b", Kind: utils.SagaKindPivot, Action: log.ok("b")},
		{Name: "c", Kind: utils.SagaKindRetryable, Action: log.ok("c"), Retry: noPause()},
	})

	expectCalls(t, log, "a", "b", "c")
	if outcome.Status != utils.SagaStatusCompleted || outcome.FailedStep != "" || outcome.Err != nil {
		t.Errorf("outcome = %+v, want completed with no failed step", outcome)
	}
	expectStatuses(t, outcome, utils.SagaStepDone, utils.SagaStepDone, utils.SagaStepDone)
	for _, s := range outcome.Steps {
		if s.Attempts != 1 {
			t.Errorf("%s attempts = %d, want 1", s.Name, s.Attempts)
		}
	}
}

func TestSagaRunner_failingCompensatableStepIsCompensatedWithEarlierStepsNewestFirst(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(noPause()), []utils.SagaStep{
		log.compensatable("a", nil),
		log.compensatable("b", nil),
		log.compensatable("c", log.failing("c", -1)),
		{Name: "d", Kind: utils.SagaKindPivot, Action: log.ok("d")},
	})

	expectCalls(t, log, "a", "b", "c", "undo c", "undo b", "undo a")
	if outcome.Status != utils.SagaStatusCompensated || outcome.FailedStep != "c" {
		t.Errorf("status, failed step = %q, %q; want compensated, c", outcome.Status, outcome.FailedStep)
	}
	if outcome.Err == nil || outcome.Err.Error() != "c failed" {
		t.Errorf("outcome error = %v, want c failed", outcome.Err)
	}
	expectStatuses(t, outcome, utils.SagaStepCompensated, utils.SagaStepCompensated, utils.SagaStepCompensated, utils.SagaStepNotRun)
}

func TestSagaRunner_failingPivotCompensatesEarlierStepsAndIsNotUndone(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(noPause()), []utils.SagaStep{
		log.compensatable("a", nil),
		{Name: "b", Kind: utils.SagaKindPivot, Action: log.failing("b", -1)},
		{Name: "c", Kind: utils.SagaKindRetryable, Action: log.ok("c"), Retry: noPause()},
	})

	expectCalls(t, log, "a", "b", "undo a")
	if outcome.Status != utils.SagaStatusCompensated {
		t.Errorf("status = %q, want compensated", outcome.Status)
	}
	expectStatuses(t, outcome, utils.SagaStepCompensated, utils.SagaStepFailed, utils.SagaStepNotRun)
}

func TestSagaRunner_retryableStepThatGivesUpLeavesSagaIncompleteAndUndoesNothing(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(noPause()), []utils.SagaStep{
		log.compensatable("a", nil),
		{Name: "b", Kind: utils.SagaKindPivot, Action: log.ok("b")},
		{Name: "c", Kind: utils.SagaKindRetryable, Action: log.failing("c", -1), Retry: noPause()},
	})

	expectCalls(t, log, "a", "b", "c", "c", "c")
	if outcome.Status != utils.SagaStatusIncomplete || outcome.FailedStep != "c" {
		t.Errorf("status, failed step = %q, %q; want incomplete, c", outcome.Status, outcome.FailedStep)
	}
	expectStatuses(t, outcome, utils.SagaStepDone, utils.SagaStepDone, utils.SagaStepFailed)
	if got := outcome.Steps[2].Attempts; got != 3 {
		t.Errorf("c attempts = %d, want 3", got)
	}
}

func TestSagaRunner_stepThatFailsOnceThenSucceedsIsDoneOnSecondAttempt(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(noPause()), []utils.SagaStep{
		{Name: "a", Kind: utils.SagaKindPivot, Action: log.failing("a", 1), Retry: noPause()},
	})

	if outcome.Status != utils.SagaStatusCompleted {
		t.Errorf("status = %q, want completed", outcome.Status)
	}
	if got := outcome.Steps[0].Attempts; got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestSagaRunner_compensationThatKeepsFailingIsRetriedRecordedAndTheRestStillRun(t *testing.T) {
	log := &callLog{}
	outcome := run(t, utils.NewSagaRunner(utils.RetryPolicy{Delays: []time.Duration{0}}), []utils.SagaStep{
		log.compensatable("a", nil),
		{Name: "b", Kind: utils.SagaKindCompensatable, Action: log.ok("b"), Compensation: log.failing("undo b", -1)},
		log.compensatable("c", log.failing("c", -1)),
	})

	expectCalls(t, log, "a", "b", "c", "undo c", "undo b", "undo b", "undo a")
	if outcome.Status != utils.SagaStatusCompensationFailed {
		t.Errorf("status = %q, want compensation-failed", outcome.Status)
	}
	if outcome.Err == nil || outcome.Err.Error() != "c failed" {
		t.Errorf("outcome error = %v, want c failed (not the compensation error)", outcome.Err)
	}
	expectStatuses(t, outcome, utils.SagaStepCompensated, utils.SagaStepCompensationFailed, utils.SagaStepCompensated)
	if err := outcome.Steps[1].Err; err == nil || err.Error() != "undo b failed" {
		t.Errorf("b error = %v, want undo b failed", err)
	}
	if outcome.Steps[0].Err != nil || outcome.Steps[2].Err != nil {
		t.Errorf("compensated steps carry errors: %v, %v", outcome.Steps[0].Err, outcome.Steps[2].Err)
	}
}

func TestSagaRunner_cancelledRequestStillCompensates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var compensationCtxErr error
	undone := false
	steps := []utils.SagaStep{
		{
			Name:   "a",
			Kind:   utils.SagaKindCompensatable,
			Action: func(context.Context) error { return nil },
			Compensation: func(c context.Context) error {
				compensationCtxErr = c.Err()
				undone = true
				return nil
			},
		},
		{Name: "b", Kind: utils.SagaKindPivot, Action: func(context.Context) error {
			cancel() // the client went away mid-run
			return errors.New("b failed")
		}},
	}

	outcome, err := utils.NewSagaRunner(utils.RetryPolicy{Delays: []time.Duration{0}}).Run(ctx, "work:1", steps)
	if err != nil {
		t.Fatalf("unexpected shape error: %v", err)
	}
	if !undone || compensationCtxErr != nil {
		t.Errorf("compensation ran = %v with ctx error %v; want it run with a live context", undone, compensationCtxErr)
	}
	if outcome.Status != utils.SagaStatusCompensated {
		t.Errorf("status = %q, want compensated", outcome.Status)
	}
}

func TestSagaRunner_forwardRetryPauseStopsWhenContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	log := &callLog{}
	outcome, err := utils.NewSagaRunner(noPause()).Run(ctx, "work:1", []utils.SagaStep{
		log.compensatable("a", nil),
		{Name: "b", Kind: utils.SagaKindPivot, Action: log.failing("b", -1), Retry: utils.RetryPolicy{Delays: []time.Duration{time.Hour}}},
	})
	if err != nil {
		t.Fatalf("unexpected shape error: %v", err)
	}

	expectCalls(t, log, "a", "b", "undo a")
	if !errors.Is(outcome.Err, context.Canceled) {
		t.Errorf("outcome error = %v, want context.Canceled", outcome.Err)
	}
	if got := outcome.Steps[1].Attempts; got != 1 {
		t.Errorf("b attempts = %d, want 1 (the pause ended the retries)", got)
	}
}

func TestSagaRunner_rejectsMalformedSagaBeforeAnyStepRuns(t *testing.T) {
	cases := []struct {
		label string
		steps func(log *callLog) []utils.SagaStep
	}{
		{"no steps", func(*callLog) []utils.SagaStep { return nil }},
		{"a duplicate name", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{l.compensatable("a", nil), l.compensatable("a", nil)}
		}},
		{"a compensatable step after the pivot", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "p", Kind: utils.SagaKindPivot, Action: l.ok("p")}, l.compensatable("a", nil)}
		}},
		{"a pivot after a retryable step", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{
				{Name: "r", Kind: utils.SagaKindRetryable, Action: l.ok("r"), Retry: noPause()},
				{Name: "p", Kind: utils.SagaKindPivot, Action: l.ok("p")},
			}
		}},
		{"two pivots", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{
				{Name: "p", Kind: utils.SagaKindPivot, Action: l.ok("p")},
				{Name: "q", Kind: utils.SagaKindPivot, Action: l.ok("q")},
			}
		}},
		{"a retryable step with no retry delays", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "r", Kind: utils.SagaKindRetryable, Action: l.ok("r")}}
		}},
		{"a negative retry delay", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "p", Kind: utils.SagaKindPivot, Action: l.ok("p"), Retry: utils.RetryPolicy{Delays: []time.Duration{-1}}}}
		}},
		{"a compensatable step with no compensation", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "a", Kind: utils.SagaKindCompensatable, Action: l.ok("a")}}
		}},
		{"a pivot with a compensation", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "p", Kind: utils.SagaKindPivot, Action: l.ok("p"), Compensation: l.ok("undo p")}}
		}},
		{"a step with no action", func(*callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "p", Kind: utils.SagaKindPivot}}
		}},
		{"an unknown kind", func(l *callLog) []utils.SagaStep {
			return []utils.SagaStep{{Name: "x", Kind: utils.SagaStepKind("optional"), Action: l.ok("x")}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			log := &callLog{}
			_, err := utils.NewSagaRunner(noPause()).Run(context.Background(), "work:1", tc.steps(log))
			var shape *utils.SagaShapeError
			if !errors.As(err, &shape) {
				t.Fatalf("error = %v, want a *SagaShapeError", err)
			}
			if len(log.calls) != 0 {
				t.Errorf("calls = %q, want none", log.calls)
			}
		})
	}
}

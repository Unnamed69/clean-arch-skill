package utils

import (
	"context"
	"fmt"
	"time"
)

// SagaStepKind says how a saga step fails. Steps run in this order, checked before step 1 runs,
// so a misordered saga fails before any side effect:
//   - SagaKindCompensatable: has a Compensation that undoes it; any number, first.
//   - SagaKindPivot: the go/no-go, at most one. Once it succeeds the work must finish; never undone.
//   - SagaKindRetryable: after the pivot; must eventually succeed, so it is retried, never undone.
type SagaStepKind string

const (
	SagaKindCompensatable SagaStepKind = "compensatable"
	SagaKindPivot         SagaStepKind = "pivot"
	SagaKindRetryable     SagaStepKind = "retryable"
)

// RetryPolicy holds the pauses before each retry; attempts = len(Delays) + 1.
type RetryPolicy struct {
	Delays []time.Duration
}

// SagaStep is one step of a saga. Compensation is set on compensatable steps only.
//
// Contracts the steps keep (the runner cannot check them):
//   - an action returns only an error: ids and idempotency keys are computed before step 1, so a
//     compensation never needs its action's result;
//   - a compensation is idempotent and a no-op when its action never took effect: the failing
//     step is compensated too, because a timed-out call may still have landed;
//   - an action is idempotent under its precomputed key, so a retry or a re-run is safe.
type SagaStep struct {
	Name         string
	Kind         SagaStepKind
	Action       func(ctx context.Context) error
	Compensation func(ctx context.Context) error
	Retry        RetryPolicy
}

// SagaStepStatus is a step's final state. Done: ran and stands. Failed: its action gave up.
// NotRun: never started.
type SagaStepStatus string

const (
	SagaStepDone               SagaStepStatus = "done"
	SagaStepFailed             SagaStepStatus = "failed"
	SagaStepCompensated        SagaStepStatus = "compensated"
	SagaStepCompensationFailed SagaStepStatus = "compensation-failed"
	SagaStepNotRun             SagaStepStatus = "not-run"
)

// SagaStepRecord is what happened to one step. Attempts counts action attempts (0 when not run).
// Err is the action's last error (Failed), the compensation's last error (CompensationFailed),
// else nil.
type SagaStepRecord struct {
	Name     string
	Kind     SagaStepKind
	Status   SagaStepStatus
	Attempts int
	Err      error
}

// SagaStatus is how a saga ended. Completed: every step done. Compensated: a step at or before
// the pivot failed and every compensation succeeded. CompensationFailed: the same, but a
// compensation gave up; its record names what is left to repair. Incomplete: a retryable step
// gave up after the pivot; nothing was undone and reconciliation finishes the work.
type SagaStatus string

const (
	SagaStatusCompleted          SagaStatus = "completed"
	SagaStatusCompensated        SagaStatus = "compensated"
	SagaStatusCompensationFailed SagaStatus = "compensation-failed"
	SagaStatusIncomplete         SagaStatus = "incomplete"
)

// SagaOutcome is the result of one run. Saga is the work's name and id
// (`replace-profile-photo:9f1c`). FailedStep is the step whose failure ended the forward run and
// Err its last error, kept apart from any compensation error; both empty when completed.
type SagaOutcome struct {
	Saga       string
	Status     SagaStatus
	Steps      []SagaStepRecord
	FailedStep string
	Err        error
}

// SagaShapeError is a malformed step list: a bug in the saga, returned before any step runs.
type SagaShapeError struct {
	Reason string
}

func (e *SagaShapeError) Error() string {
	return "saga shape: " + e.Reason
}

// SagaRunner runs sagas (CA-03 generic control flow, CA-28): work spanning several stores or
// services, where each step commits on its own and a failure is undone by running the earlier
// steps' compensations in reverse. Stdlib only; it calls only the functions it is handed and keeps
// no state between runs, so one runner is built in Wire() and handed to each saga interactor
// (CA-05). Compensations run under context.WithoutCancel, so a cancelled request still compensates.
type SagaRunner struct {
	compensationRetry RetryPolicy
}

// NewSagaRunner takes how a failing compensation is retried before it is recorded as failed.
func NewSagaRunner(compensationRetry RetryPolicy) *SagaRunner {
	return &SagaRunner{compensationRetry: compensationRetry}
}

// Run runs steps in order. A step failure never returns an error (the outcome carries it); the
// error is a *SagaShapeError only. A forward retry pause ends early when ctx is done, failing the
// step with ctx.Err().
func (r *SagaRunner) Run(ctx context.Context, saga string, steps []SagaStep) (SagaOutcome, error) {
	if err := r.checkShape(steps); err != nil {
		return SagaOutcome{}, err
	}
	records := make([]SagaStepRecord, len(steps))
	for i, step := range steps {
		records[i] = SagaStepRecord{Name: step.Name, Kind: step.Kind, Status: SagaStepNotRun}
	}
	for i, step := range steps {
		attempts, err := r.attempt(ctx, step.Action, step.Retry)
		records[i].Attempts = attempts
		if err == nil {
			records[i].Status = SagaStepDone
			continue
		}
		records[i].Status = SagaStepFailed
		records[i].Err = err
		if step.Kind == SagaKindRetryable {
			return SagaOutcome{Saga: saga, Status: SagaStatusIncomplete, Steps: records, FailedStep: step.Name, Err: err}, nil
		}
		status := SagaStatusCompensated
		if !r.compensate(context.WithoutCancel(ctx), steps, records, i) {
			status = SagaStatusCompensationFailed
		}
		return SagaOutcome{Saga: saga, Status: status, Steps: records, FailedStep: step.Name, Err: err}, nil
	}
	return SagaOutcome{Saga: saga, Status: SagaStatusCompleted, Steps: records}, nil
}

// compensate undoes every compensatable step up to and including failedIndex, newest first, and
// reports whether all succeeded.
func (r *SagaRunner) compensate(ctx context.Context, steps []SagaStep, records []SagaStepRecord, failedIndex int) bool {
	allUndone := true
	for i := failedIndex; i >= 0; i-- {
		if steps[i].Kind != SagaKindCompensatable {
			continue
		}
		if _, err := r.attempt(ctx, steps[i].Compensation, r.compensationRetry); err != nil {
			records[i].Status = SagaStepCompensationFailed
			records[i].Err = err
			allUndone = false
			continue
		}
		records[i].Status = SagaStepCompensated
		records[i].Err = nil
	}
	return allUndone
}

// attempt runs work until it succeeds or the retry policy is spent; it returns the attempts made
// and the last error.
func (r *SagaRunner) attempt(ctx context.Context, work func(context.Context) error, retry RetryPolicy) (int, error) {
	attempts := len(retry.Delays) + 1
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err = work(ctx); err == nil {
			return attempt, nil
		}
		if attempt == attempts {
			break
		}
		if pauseErr := r.pause(ctx, retry.Delays[attempt-1]); pauseErr != nil {
			return attempt, fmt.Errorf("%w; last attempt: %w", pauseErr, err)
		}
	}
	return attempts, err
}

// pause waits d, or returns ctx.Err() when ctx is done first.
func (r *SagaRunner) pause(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *SagaRunner) checkShape(steps []SagaStep) error {
	if len(steps) == 0 {
		return &SagaShapeError{Reason: "a saga needs at least one step"}
	}
	names := make(map[string]bool, len(steps))
	previousRank := 0
	seenPivot := false
	for _, step := range steps {
		if names[step.Name] {
			return &SagaShapeError{Reason: fmt.Sprintf("step name %q is used twice", step.Name)}
		}
		names[step.Name] = true
		rank, known := step.Kind.rank()
		if !known {
			return &SagaShapeError{Reason: fmt.Sprintf("step %q has unknown kind %q", step.Name, step.Kind)}
		}
		if rank < previousRank {
			return &SagaShapeError{Reason: fmt.Sprintf("step %q (%s) is out of order: compensatable steps, then at most one pivot, then retryable steps", step.Name, step.Kind)}
		}
		if step.Kind == SagaKindPivot && seenPivot {
			return &SagaShapeError{Reason: fmt.Sprintf("step %q is a second pivot: a saga has at most one", step.Name)}
		}
		previousRank = rank
		seenPivot = seenPivot || step.Kind == SagaKindPivot
		if err := r.checkStep(step); err != nil {
			return err
		}
	}
	return nil
}

// checkStep checks one step's own fields: an action, a compensation exactly when compensatable,
// retry delays on a retryable step, no negative delay.
func (r *SagaRunner) checkStep(step SagaStep) error {
	if step.Action == nil {
		return &SagaShapeError{Reason: fmt.Sprintf("step %q has no action", step.Name)}
	}
	if step.Kind == SagaKindCompensatable && step.Compensation == nil {
		return &SagaShapeError{Reason: fmt.Sprintf("compensatable step %q has no compensation", step.Name)}
	}
	if step.Kind != SagaKindCompensatable && step.Compensation != nil {
		return &SagaShapeError{Reason: fmt.Sprintf("%s step %q has a compensation: only compensatable steps are undone", step.Kind, step.Name)}
	}
	if step.Kind == SagaKindRetryable && len(step.Retry.Delays) == 0 {
		return &SagaShapeError{Reason: fmt.Sprintf("retryable step %q has no retry delays", step.Name)}
	}
	for _, d := range step.Retry.Delays {
		if d < 0 {
			return &SagaShapeError{Reason: fmt.Sprintf("step %q has a negative retry delay", step.Name)}
		}
	}
	return nil
}

// rank orders the kinds; known is false for a kind outside the three constants.
func (k SagaStepKind) rank() (rank int, known bool) {
	switch k {
	case SagaKindCompensatable:
		return 0, true
	case SagaKindPivot:
		return 1, true
	case SagaKindRetryable:
		return 2, true
	}
	return 0, false
}

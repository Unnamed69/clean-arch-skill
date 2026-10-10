/**
 * Ring 0: generic control flow (CA-03, CA-28). A saga is work that spans several stores or
 * services, so no single transaction covers it: each step commits on its own, and a failure is
 * undone by running the earlier steps' compensations in reverse. Stdlib only; the runner calls
 * only the functions it is handed and keeps no state between runs.
 *
 * Step kinds, in this order (checked before step 1 runs, so a misordered saga fails before any
 * side effect):
 *   - `compensatable`: has a `compensation` that undoes it; any number, first.
 *   - `pivot`: the go/no-go, at most one. Once it succeeds the work must finish; never undone.
 *   - `retryable`: after the pivot; must eventually succeed, so it is retried, never undone.
 *
 * Contracts the steps keep (the runner cannot check them):
 *   - an action returns nothing: ids and idempotency keys are computed before step 1, so a
 *     compensation never needs its action's result;
 *   - a compensation is idempotent and a no-op when its action never took effect: the failing
 *     step is compensated too, because a timed-out call may still have landed;
 *   - an action is idempotent under its precomputed key, so a retry or a re-run is safe.
 */

/** Pauses before each retry, in milliseconds; attempts = `delaysMs.length + 1`. */
export interface RetryPolicy {
  readonly delaysMs: readonly number[];
}

export type SagaStep =
  | {
      readonly kind: "compensatable";
      readonly name: string;
      readonly action: () => Promise<void>;
      readonly compensation: () => Promise<void>;
      readonly retry?: RetryPolicy;
    }
  | { readonly kind: "pivot"; readonly name: string; readonly action: () => Promise<void>; readonly retry?: RetryPolicy }
  | { readonly kind: "retryable"; readonly name: string; readonly action: () => Promise<void>; readonly retry: RetryPolicy };

export type SagaStepKind = SagaStep["kind"];

/** `done`: ran and stands. `failed`: its action gave up. `not-run`: never started. */
export type SagaStepStatus = "done" | "failed" | "compensated" | "compensation-failed" | "not-run";

export interface SagaStepRecord {
  readonly name: string;
  readonly kind: SagaStepKind;
  readonly status: SagaStepStatus;
  /** Action attempts made; 0 when not run. */
  readonly attempts: number;
  /** The action's last error (`failed`), the compensation's last error (`compensation-failed`), else null. */
  readonly error: unknown;
}

/**
 * `completed`: every step done. `compensated`: a step at or before the pivot failed and every
 * compensation succeeded. `compensation-failed`: the same, but a compensation gave up; its record
 * names what is left to repair. `incomplete`: a retryable step gave up after the pivot; nothing was
 * undone and reconciliation finishes the work.
 */
export type SagaStatus = "completed" | "compensated" | "compensation-failed" | "incomplete";

export interface SagaOutcome {
  /** The work's name and id, e.g. `replace-profile-photo:9f1c`. */
  readonly saga: string;
  readonly status: SagaStatus;
  readonly steps: readonly SagaStepRecord[];
  /** The step whose failure ended the forward run; null when completed. */
  readonly failedStep: string | null;
  /** That step's last error, kept apart from any compensation error; null when completed. */
  readonly error: unknown;
}

/** A malformed step list: a bug in the saga, raised before any step runs. */
export class SagaShapeError extends Error {}

interface Attempt {
  readonly ok: boolean;
  readonly attempts: number;
  readonly error: unknown;
}

/**
 * Runs sagas. Stateless: built once in `wire()` and handed to each saga interactor (CA-05).
 * Compensations close over nothing that cancels them (no request `AbortSignal`), so a cancelled
 * request still compensates.
 */
export class SagaRunner {
  private static readonly KIND_ORDER: Readonly<Record<SagaStepKind, number>> = { compensatable: 0, pivot: 1, retryable: 2 };
  private static readonly NO_RETRY: RetryPolicy = { delaysMs: [] };

  /** @param compensationRetry how a failing compensation is retried before it is recorded as failed */
  constructor(private readonly compensationRetry: RetryPolicy) {}

  /** Runs `steps` in order. A step failure never throws (the outcome carries it); only `SagaShapeError` does. */
  async run(saga: string, steps: readonly SagaStep[]): Promise<SagaOutcome> {
    this.checkShape(steps);
    const records: SagaStepRecord[] = steps.map((step) => this.record(step, "not-run", 0, null));
    for (const [index, step] of steps.entries()) {
      const result = await this.attempt(step.action, step.retry ?? SagaRunner.NO_RETRY);
      if (result.ok) {
        records[index] = this.record(step, "done", result.attempts, null);
        continue;
      }
      records[index] = this.record(step, "failed", result.attempts, result.error);
      if (step.kind === "retryable") return this.outcome(saga, "incomplete", records, step.name, result.error);
      const allUndone = await this.compensate(steps, records, index);
      return this.outcome(saga, allUndone ? "compensated" : "compensation-failed", records, step.name, result.error);
    }
    return this.outcome(saga, "completed", records, null, null);
  }

  /** Compensates every compensatable step up to and including `failedIndex`, newest first; true when all succeeded. */
  private async compensate(steps: readonly SagaStep[], records: SagaStepRecord[], failedIndex: number): Promise<boolean> {
    let allUndone = true;
    for (let index = failedIndex; index >= 0; index--) {
      const step = steps[index];
      const record = records[index];
      if (step?.kind !== "compensatable" || record === undefined) continue;
      const result = await this.attempt(step.compensation, this.compensationRetry);
      records[index] = result.ok
        ? this.record(step, "compensated", record.attempts, null)
        : this.record(step, "compensation-failed", record.attempts, result.error);
      allUndone = allUndone && result.ok;
    }
    return allUndone;
  }

  private async attempt(work: () => Promise<void>, retry: RetryPolicy): Promise<Attempt> {
    const attempts = retry.delaysMs.length + 1;
    let error: unknown = null;
    for (let attempt = 1; attempt <= attempts; attempt++) {
      try {
        await work();
        return { ok: true, attempts: attempt, error: null };
      } catch (caught) {
        error = caught;
      }
      const delay = retry.delaysMs[attempt - 1];
      if (delay !== undefined) await this.pause(delay);
    }
    return { ok: false, attempts, error };
  }

  private checkShape(steps: readonly SagaStep[]): void {
    if (steps.length === 0) throw new SagaShapeError("a saga needs at least one step");
    const names = new Set<string>();
    let previousRank = 0;
    for (const step of steps) {
      if (names.has(step.name)) throw new SagaShapeError(`step name \`${step.name}\` is used twice`);
      names.add(step.name);
      const rank = SagaRunner.KIND_ORDER[step.kind];
      if (rank < previousRank) {
        throw new SagaShapeError(`step \`${step.name}\` (${step.kind}) is out of order: compensatable steps, then at most one pivot, then retryable steps`);
      }
      if (step.kind === "pivot" && previousRank === SagaRunner.KIND_ORDER.pivot) {
        throw new SagaShapeError(`step \`${step.name}\` is a second pivot: a saga has at most one`);
      }
      previousRank = rank;
      if (step.kind === "retryable" && step.retry.delaysMs.length === 0) {
        throw new SagaShapeError(`retryable step \`${step.name}\` has no retry delays`);
      }
      if (step.retry?.delaysMs.some((delay) => this.invalidDelay(delay))) {
        throw new SagaShapeError(`step \`${step.name}\` has a negative or non-finite retry delay`);
      }
    }
  }

  private invalidDelay(delay: number): boolean {
    return Number.isNaN(delay) || delay < 0 || delay === Number.POSITIVE_INFINITY;
  }

  private record(step: SagaStep, status: SagaStepStatus, attempts: number, error: unknown): SagaStepRecord {
    return { name: step.name, kind: step.kind, status, attempts, error };
  }

  private outcome(saga: string, status: SagaStatus, steps: readonly SagaStepRecord[], failedStep: string | null, error: unknown): SagaOutcome {
    return { saga, status, steps, failedStep, error };
  }

  private pause(ms: number): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, ms));
  }
}

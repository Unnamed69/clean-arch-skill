"""Ring 0: generic control flow (CA-03, CA-28). A saga is work that spans several stores or
services, so no single transaction covers it: each step commits on its own, and a failure is
undone by running the earlier steps' compensations in reverse. Stdlib only; the runner calls only
the functions it is handed and keeps no state between runs.

Step kinds, in this order (checked before step 1 runs, so a misordered saga fails before any side
effect):
  - `SagaCompensatableStep`: has a `compensation` that undoes it; any number, first.
  - `SagaPivotStep`: the go/no-go, at most one. Once it succeeds the work must finish; never undone.
  - `SagaRetryableStep`: after the pivot; must eventually succeed, so it is retried, never undone.

Contracts the steps keep (the runner cannot check them):
  - an action returns nothing: ids and idempotency keys are computed before step 1, so a
    compensation never needs its action's result;
  - a compensation is idempotent and a no-op when its action never took effect: the failing step
    is compensated too, because a timed-out call may still have landed;
  - an action is idempotent under its precomputed key, so a retry or a re-run is safe.
"""

from __future__ import annotations

import asyncio
import math
from collections.abc import Awaitable, Callable, Sequence
from dataclasses import dataclass
from typing import ClassVar, Literal

type SagaAction = Callable[[], Awaitable[None]]
type SagaStepKind = Literal["compensatable", "pivot", "retryable"]
# `done`: ran and stands. `failed`: its action gave up. `not-run`: never started.
type SagaStepStatus = Literal["done", "failed", "compensated", "compensation-failed", "not-run"]
# `completed`: every step done. `compensated`: a step at or before the pivot failed and every
# compensation succeeded. `compensation-failed`: the same, but a compensation gave up; its record
# names what is left to repair. `incomplete`: a retryable step gave up after the pivot; nothing was
# undone and reconciliation finishes the work.
type SagaStatus = Literal["completed", "compensated", "compensation-failed", "incomplete"]


@dataclass(frozen=True, slots=True)
class RetryPolicy:
    """Pauses before each retry, in seconds; attempts = `len(delays_s) + 1`."""

    delays_s: tuple[float, ...] = ()


@dataclass(frozen=True, slots=True)
class SagaCompensatableStep:
    kind: ClassVar[SagaStepKind] = "compensatable"
    name: str
    action: SagaAction
    compensation: SagaAction
    retry: RetryPolicy = RetryPolicy()


@dataclass(frozen=True, slots=True)
class SagaPivotStep:
    kind: ClassVar[SagaStepKind] = "pivot"
    name: str
    action: SagaAction
    retry: RetryPolicy = RetryPolicy()


@dataclass(frozen=True, slots=True)
class SagaRetryableStep:
    kind: ClassVar[SagaStepKind] = "retryable"
    name: str
    action: SagaAction
    retry: RetryPolicy


type SagaStep = SagaCompensatableStep | SagaPivotStep | SagaRetryableStep


@dataclass(frozen=True, slots=True)
class SagaStepRecord:
    name: str
    kind: SagaStepKind
    status: SagaStepStatus
    # Action attempts made; 0 when not run.
    attempts: int
    # The action's last error (`failed`), the compensation's last error (`compensation-failed`), else None.
    error: Exception | None


@dataclass(frozen=True, slots=True)
class SagaOutcome:
    # The work's name and id, e.g. `replace-profile-photo:9f1c`.
    saga: str
    status: SagaStatus
    steps: tuple[SagaStepRecord, ...]
    # The step whose failure ended the forward run; None when completed.
    failed_step: str | None
    # That step's last error, kept apart from any compensation error; None when completed.
    error: Exception | None


class SagaShapeError(ValueError):
    """A malformed step list: a bug in the saga, raised before any step runs."""


@dataclass(frozen=True, slots=True)
class _Attempt:
    ok: bool
    attempts: int
    error: Exception | None


class SagaRunner:
    """Runs sagas. Stateless: built once in `wire()` and handed to each saga interactor (CA-05).

    Compensations run outside the caller's cancellation: a run cancelled during a forward step
    still compensates (the step's outcome is unknown, so it counts as failed), a cancel during the
    compensations does not stop them, and either way `CancelledError` is re-raised afterwards with
    no outcome.
    """

    _KIND_ORDER: ClassVar[tuple[SagaStepKind, ...]] = ("compensatable", "pivot", "retryable")

    def __init__(self, compensation_retry: RetryPolicy) -> None:
        """`compensation_retry`: how a failing compensation is retried before it is recorded as failed."""
        self._compensation_retry = compensation_retry

    async def run(self, saga: str, steps: Sequence[SagaStep]) -> SagaOutcome:
        """Runs `steps` in order. A step failure never raises (the outcome carries it); only
        `SagaShapeError` does, and `CancelledError` after compensating a cancelled run.

        Example:
            >>> await saga_runner.run(  # doctest: +SKIP
            ...     "replace-profile-photo:9f1c",
            ...     [SagaCompensatableStep("upload-new-photo", upload, delete_upload),
            ...      SagaPivotStep("point-user-at-new-photo", point_user)],
            ... )
            SagaOutcome(saga='replace-profile-photo:9f1c', status='completed',
                        steps=(SagaStepRecord(name='upload-new-photo', kind='compensatable', status='done',
                                              attempts=1, error=None), ...),
                        failed_step=None, error=None)
        """
        self._check_shape(steps)
        records = [self._record(step, "not-run", 0, None) for step in steps]
        for index, step in enumerate(steps):
            try:
                result = await self._attempt(step.action, step.retry)
            except asyncio.CancelledError:
                if not isinstance(step, SagaRetryableStep):
                    await self._compensate_through_cancellation(steps, records, index)
                raise
            if result.ok:
                records[index] = self._record(step, "done", result.attempts, None)
                continue
            records[index] = self._record(step, "failed", result.attempts, result.error)
            if isinstance(step, SagaRetryableStep):
                return self._outcome(saga, "incomplete", records, step.name, result.error)
            all_undone, cancelled = await self._compensate_through_cancellation(steps, records, index)
            if cancelled:
                raise asyncio.CancelledError
            status: SagaStatus = "compensated" if all_undone else "compensation-failed"
            return self._outcome(saga, status, records, step.name, result.error)
        return self._outcome(saga, "completed", records, None, None)

    async def _compensate(
        self, steps: Sequence[SagaStep], records: list[SagaStepRecord], failed_index: int
    ) -> bool:
        """Compensates every compensatable step up to and including `failed_index`, newest first;
        True when all succeeded.

        Example:
            >>> await saga_runner._compensate(steps, records, 1)  # doctest: +SKIP
            True
        """
        all_undone = True
        for index in range(failed_index, -1, -1):
            step = steps[index]
            if not isinstance(step, SagaCompensatableStep):
                continue
            result = await self._attempt(step.compensation, self._compensation_retry)
            attempts = records[index].attempts
            records[index] = (
                self._record(step, "compensated", attempts, None)
                if result.ok
                else self._record(step, "compensation-failed", attempts, result.error)
            )
            all_undone = all_undone and result.ok
        return all_undone

    async def _compensate_through_cancellation(
        self, steps: Sequence[SagaStep], records: list[SagaStepRecord], failed_index: int
    ) -> tuple[bool, bool]:
        """Runs `_compensate` in its own task and waits for it through any cancel; returns
        (all undone, a cancel arrived meanwhile) so the caller re-raises it afterwards.

        Example:
            >>> await saga_runner._compensate_through_cancellation(steps, records, 1)  # doctest: +SKIP
            (True, False)
        """
        compensations = asyncio.ensure_future(self._compensate(steps, records, failed_index))
        cancelled = False
        while not compensations.done():
            try:
                await asyncio.shield(compensations)
            except asyncio.CancelledError:
                cancelled = True
        return compensations.result(), cancelled

    async def _attempt(self, work: SagaAction, retry: RetryPolicy) -> _Attempt:
        """Runs `work` until it succeeds or `retry` is spent; the attempts made and the last error.

        Example:
            >>> await saga_runner._attempt(upload, RetryPolicy((0.1, 0.4)))  # doctest: +SKIP
            _Attempt(ok=True, attempts=1, error=None)
        """
        attempts = len(retry.delays_s) + 1
        error: Exception | None = None
        for attempt in range(1, attempts + 1):
            try:
                await work()
                return _Attempt(ok=True, attempts=attempt, error=None)
            except Exception as caught:
                error = caught
            if attempt < attempts:
                await asyncio.sleep(retry.delays_s[attempt - 1])
        return _Attempt(ok=False, attempts=attempts, error=error)

    def _check_shape(self, steps: Sequence[SagaStep]) -> None:
        """Raises `SagaShapeError` for an empty, duplicate-named, misordered or badly retried step list.

        Example:
            >>> async def point_user() -> None: ...
            >>> saga_runner = SagaRunner(RetryPolicy())
            >>> saga_runner._check_shape([SagaPivotStep("point-user-at-new-photo", point_user)])
        """
        if not steps:
            raise SagaShapeError("a saga needs at least one step")
        names: set[str] = set()
        previous_rank = 0
        pivot_rank = self._KIND_ORDER.index("pivot")
        for step in steps:
            if step.name in names:
                raise SagaShapeError(f"step name `{step.name}` is used twice")
            names.add(step.name)
            rank = self._KIND_ORDER.index(step.kind)
            if rank < previous_rank:
                raise SagaShapeError(
                    f"step `{step.name}` ({step.kind}) is out of order: compensatable steps, "
                    "then at most one pivot, then retryable steps"
                )
            if step.kind == "pivot" and previous_rank == pivot_rank:
                raise SagaShapeError(f"step `{step.name}` is a second pivot: a saga has at most one")
            previous_rank = rank
            if isinstance(step, SagaRetryableStep) and len(step.retry.delays_s) == 0:
                raise SagaShapeError(f"retryable step `{step.name}` has no retry delays")
            if any(self._invalid_delay(delay) for delay in step.retry.delays_s):
                raise SagaShapeError(f"step `{step.name}` has a negative or non-finite retry delay")

    def _invalid_delay(self, delay: float) -> bool:
        """True for a negative, NaN or infinite retry delay.

        Example:
            >>> SagaRunner(RetryPolicy())._invalid_delay(-0.1)
            True
        """
        return math.isnan(delay) or delay < 0 or delay == math.inf

    def _record(
        self, step: SagaStep, status: SagaStepStatus, attempts: int, error: Exception | None
    ) -> SagaStepRecord:
        """The record of one step.

        Example:
            >>> async def point_user() -> None: ...
            >>> step = SagaPivotStep("point-user-at-new-photo", point_user)
            >>> SagaRunner(RetryPolicy())._record(step, "done", 1, None)
            SagaStepRecord(name='point-user-at-new-photo', kind='pivot', status='done', attempts=1,
                           error=None)
        """
        return SagaStepRecord(step.name, step.kind, status, attempts, error)

    def _outcome(
        self,
        saga: str,
        status: SagaStatus,
        records: list[SagaStepRecord],
        failed_step: str | None,
        error: Exception | None,
    ) -> SagaOutcome:
        """The outcome of one run.

        Example:
            >>> SagaRunner(RetryPolicy())._outcome("replace-profile-photo:9f1c", "completed", [], None, None)
            SagaOutcome(saga='replace-profile-photo:9f1c', status='completed', steps=(), failed_step=None,
                        error=None)
        """
        return SagaOutcome(saga, status, tuple(records), failed_step, error)

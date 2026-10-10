from __future__ import annotations

import asyncio
import math

import pytest

from app.utils.saga import (
    RetryPolicy,
    SagaAction,
    SagaCompensatableStep,
    SagaPivotStep,
    SagaRetryableStep,
    SagaRunner,
    SagaShapeError,
    SagaStep,
)

NO_PAUSE = RetryPolicy((0, 0))


class CallLog:
    """Records every action and compensation call, in order."""

    def __init__(self) -> None:
        self.calls: list[str] = []

    def ok(self, label: str) -> SagaAction:
        async def call() -> None:
            self.calls.append(label)

        return call

    def failing(self, label: str, failures: float = math.inf) -> SagaAction:
        failed = 0

        async def call() -> None:
            nonlocal failed
            self.calls.append(label)
            if failed < failures:
                failed += 1
                raise RuntimeError(f"{label} failed")

        return call


def compensatable(log: CallLog, name: str, action: SagaAction | None = None) -> SagaCompensatableStep:
    return SagaCompensatableStep(name, action or log.ok(name), log.ok(f"undo {name}"))


async def test_runs_every_step_in_order_and_completes() -> None:
    log = CallLog()
    outcome = await SagaRunner(NO_PAUSE).run(
        "work:1",
        [
            compensatable(log, "a"),
            SagaPivotStep("b", log.ok("b")),
            SagaRetryableStep("c", log.ok("c"), NO_PAUSE),
        ],
    )

    assert log.calls == ["a", "b", "c"]
    assert outcome.status == "completed"
    assert outcome.failed_step is None
    assert [(s.name, s.status, s.attempts) for s in outcome.steps] == [
        ("a", "done", 1),
        ("b", "done", 1),
        ("c", "done", 1),
    ]


async def test_a_failing_compensatable_step_is_compensated_with_the_steps_before_it_newest_first() -> None:
    log = CallLog()
    outcome = await SagaRunner(NO_PAUSE).run(
        "work:1",
        [
            compensatable(log, "a"),
            compensatable(log, "b"),
            compensatable(log, "c", log.failing("c")),
            SagaPivotStep("d", log.ok("d")),
        ],
    )

    assert log.calls == ["a", "b", "c", "undo c", "undo b", "undo a"]
    assert outcome.status == "compensated"
    assert outcome.failed_step == "c"
    assert str(outcome.error) == "c failed"
    assert [s.status for s in outcome.steps] == ["compensated", "compensated", "compensated", "not-run"]


async def test_a_failing_pivot_compensates_the_steps_before_it_and_is_not_undone_itself() -> None:
    log = CallLog()
    outcome = await SagaRunner(NO_PAUSE).run(
        "work:1",
        [
            compensatable(log, "a"),
            SagaPivotStep("b", log.failing("b")),
            SagaRetryableStep("c", log.ok("c"), NO_PAUSE),
        ],
    )

    assert log.calls == ["a", "b", "undo a"]
    assert outcome.status == "compensated"
    assert [s.status for s in outcome.steps] == ["compensated", "failed", "not-run"]


async def test_a_retryable_step_that_gives_up_leaves_the_saga_incomplete_and_undoes_nothing() -> None:
    log = CallLog()
    outcome = await SagaRunner(NO_PAUSE).run(
        "work:1",
        [
            compensatable(log, "a"),
            SagaPivotStep("b", log.ok("b")),
            SagaRetryableStep("c", log.failing("c"), NO_PAUSE),
        ],
    )

    assert log.calls == ["a", "b", "c", "c", "c"]
    assert outcome.status == "incomplete"
    assert outcome.failed_step == "c"
    assert [(s.status, s.attempts) for s in outcome.steps] == [("done", 1), ("done", 1), ("failed", 3)]


async def test_a_step_that_fails_once_then_succeeds_is_done_on_its_second_attempt() -> None:
    log = CallLog()
    outcome = await SagaRunner(NO_PAUSE).run("work:1", [SagaPivotStep("a", log.failing("a", 1), NO_PAUSE)])

    assert outcome.status == "completed"
    assert outcome.steps[0].attempts == 2


async def test_a_compensation_that_keeps_failing_is_retried_recorded_and_the_rest_still_run() -> None:
    log = CallLog()
    outcome = await SagaRunner(RetryPolicy((0,))).run(
        "work:1",
        [
            compensatable(log, "a"),
            SagaCompensatableStep("b", log.ok("b"), log.failing("undo b")),
            compensatable(log, "c", log.failing("c")),
        ],
    )

    assert log.calls == ["a", "b", "c", "undo c", "undo b", "undo b", "undo a"]
    assert outcome.status == "compensation-failed"
    assert str(outcome.error) == "c failed"
    assert [(s.name, s.status, str(s.error) if s.error else None) for s in outcome.steps] == [
        ("a", "compensated", None),
        ("b", "compensation-failed", "undo b failed"),
        ("c", "compensated", None),
    ]


async def test_a_cancelled_run_compensates_then_reraises() -> None:
    log = CallLog()
    started = asyncio.Event()

    async def hang() -> None:
        log.calls.append("b")
        started.set()
        await asyncio.Event().wait()

    run = asyncio.create_task(
        SagaRunner(NO_PAUSE).run(
            "work:1",
            [
                compensatable(log, "a"),
                SagaCompensatableStep("b", hang, log.ok("undo b")),
                SagaPivotStep("c", log.ok("c")),
            ],
        )
    )
    await started.wait()
    run.cancel()

    with pytest.raises(asyncio.CancelledError):
        await run
    assert log.calls == ["a", "b", "undo b", "undo a"]


async def test_a_second_cancel_does_not_stop_the_compensations() -> None:
    log = CallLog()
    started = asyncio.Event()
    undo_started = asyncio.Event()
    release_undo = asyncio.Event()

    async def hang() -> None:
        started.set()
        await asyncio.Event().wait()

    async def slow_undo() -> None:
        undo_started.set()
        await release_undo.wait()
        log.calls.append("undo a")

    run = asyncio.create_task(
        SagaRunner(NO_PAUSE).run(
            "work:1", [SagaCompensatableStep("a", log.ok("a"), slow_undo), SagaPivotStep("b", hang)]
        )
    )
    await started.wait()
    run.cancel()
    await undo_started.wait()
    run.cancel()
    await asyncio.sleep(0)
    release_undo.set()

    with pytest.raises(asyncio.CancelledError):
        await run
    assert log.calls == ["a", "undo a"]


async def test_a_cancel_during_compensation_after_a_failure_does_not_stop_it() -> None:
    log = CallLog()
    undo_started = asyncio.Event()
    release_undo = asyncio.Event()

    async def slow_undo() -> None:
        undo_started.set()
        await release_undo.wait()
        log.calls.append("undo b")

    run = asyncio.create_task(
        SagaRunner(NO_PAUSE).run(
            "work:1",
            [
                compensatable(log, "a"),
                SagaCompensatableStep("b", log.ok("b"), slow_undo),
                SagaPivotStep("c", log.failing("c")),
            ],
        )
    )
    await undo_started.wait()
    run.cancel()
    await asyncio.sleep(0)
    release_undo.set()

    with pytest.raises(asyncio.CancelledError):
        await run
    assert log.calls == ["a", "b", "c", "undo b", "undo a"]


def _malformed(log: CallLog) -> dict[str, list[SagaStep]]:
    return {
        "no steps": [],
        "a duplicate name": [compensatable(log, "a"), compensatable(log, "a")],
        "a compensatable step after the pivot": [SagaPivotStep("p", log.ok("p")), compensatable(log, "a")],
        "a pivot after a retryable step": [
            SagaRetryableStep("r", log.ok("r"), NO_PAUSE),
            SagaPivotStep("p", log.ok("p")),
        ],
        "two pivots": [SagaPivotStep("p", log.ok("p")), SagaPivotStep("q", log.ok("q"))],
        "a retryable step with no retry delays": [SagaRetryableStep("r", log.ok("r"), RetryPolicy(()))],
        "a negative retry delay": [SagaPivotStep("p", log.ok("p"), RetryPolicy((-1,)))],
        "a non-finite retry delay": [SagaPivotStep("p", log.ok("p"), RetryPolicy((math.nan,)))],
    }


@pytest.mark.parametrize("label", list(_malformed(CallLog())))
async def test_rejects_a_malformed_saga_before_any_step_runs(label: str) -> None:
    log = CallLog()

    with pytest.raises(SagaShapeError):
        await SagaRunner(NO_PAUSE).run("work:1", _malformed(log)[label])
    assert log.calls == []

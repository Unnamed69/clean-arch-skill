import { describe, expect, it } from "vitest";
import { SagaRunner, SagaShapeError, type SagaStep } from "../../../src/utils/saga";

const NO_PAUSE = { delaysMs: [0, 0] };

/** Records every action and compensation call, in order. */
class CallLog {
  readonly calls: string[] = [];

  ok(label: string): () => Promise<void> {
    return async () => {
      this.calls.push(label);
    };
  }

  failing(label: string, failures = Number.POSITIVE_INFINITY): () => Promise<void> {
    let failed = 0;
    return async () => {
      this.calls.push(label);
      if (failed < failures) {
        failed++;
        throw new Error(`${label} failed`);
      }
    };
  }
}

function compensatable(log: CallLog, name: string, action = log.ok(name)): SagaStep {
  return { kind: "compensatable", name, action, compensation: log.ok(`undo ${name}`) };
}

describe("SagaRunner", () => {
  it("runs every step in order and completes", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner(NO_PAUSE).run("work:1", [
      compensatable(log, "a"),
      { kind: "pivot", name: "b", action: log.ok("b") },
      { kind: "retryable", name: "c", action: log.ok("c"), retry: NO_PAUSE },
    ]);

    expect(log.calls).toEqual(["a", "b", "c"]);
    expect(outcome.status).toBe("completed");
    expect(outcome.failedStep).toBeNull();
    expect(outcome.steps.map((s) => [s.name, s.status, s.attempts])).toEqual([["a", "done", 1], ["b", "done", 1], ["c", "done", 1]]);
  });

  it("a failing compensatable step is compensated with the steps before it, newest first", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner(NO_PAUSE).run("work:1", [
      compensatable(log, "a"),
      compensatable(log, "b"),
      compensatable(log, "c", log.failing("c")),
      { kind: "pivot", name: "d", action: log.ok("d") },
    ]);

    expect(log.calls).toEqual(["a", "b", "c", "undo c", "undo b", "undo a"]);
    expect(outcome.status).toBe("compensated");
    expect(outcome.failedStep).toBe("c");
    expect(outcome.error).toEqual(new Error("c failed"));
    expect(outcome.steps.map((s) => s.status)).toEqual(["compensated", "compensated", "compensated", "not-run"]);
  });

  it("a failing pivot compensates the steps before it and is not undone itself", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner(NO_PAUSE).run("work:1", [
      compensatable(log, "a"),
      { kind: "pivot", name: "b", action: log.failing("b") },
      { kind: "retryable", name: "c", action: log.ok("c"), retry: NO_PAUSE },
    ]);

    expect(log.calls).toEqual(["a", "b", "undo a"]);
    expect(outcome.status).toBe("compensated");
    expect(outcome.steps.map((s) => s.status)).toEqual(["compensated", "failed", "not-run"]);
  });

  it("a retryable step that gives up leaves the saga incomplete and undoes nothing", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner(NO_PAUSE).run("work:1", [
      compensatable(log, "a"),
      { kind: "pivot", name: "b", action: log.ok("b") },
      { kind: "retryable", name: "c", action: log.failing("c"), retry: NO_PAUSE },
    ]);

    expect(log.calls).toEqual(["a", "b", "c", "c", "c"]);
    expect(outcome.status).toBe("incomplete");
    expect(outcome.failedStep).toBe("c");
    expect(outcome.steps.map((s) => [s.status, s.attempts])).toEqual([["done", 1], ["done", 1], ["failed", 3]]);
  });

  it("a step that fails once then succeeds is done on its second attempt", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner(NO_PAUSE).run("work:1", [
      { kind: "pivot", name: "a", action: log.failing("a", 1), retry: NO_PAUSE },
    ]);

    expect(outcome.status).toBe("completed");
    expect(outcome.steps[0]?.attempts).toBe(2);
  });

  it("a compensation that keeps failing is retried, recorded, and the rest still run", async () => {
    const log = new CallLog();
    const outcome = await new SagaRunner({ delaysMs: [0] }).run("work:1", [
      compensatable(log, "a"),
      { kind: "compensatable", name: "b", action: log.ok("b"), compensation: log.failing("undo b") },
      compensatable(log, "c", log.failing("c")),
    ]);

    expect(log.calls).toEqual(["a", "b", "c", "undo c", "undo b", "undo b", "undo a"]);
    expect(outcome.status).toBe("compensation-failed");
    expect(outcome.error).toEqual(new Error("c failed"));
    expect(outcome.steps.map((s) => [s.name, s.status, s.error])).toEqual([
      ["a", "compensated", null],
      ["b", "compensation-failed", new Error("undo b failed")],
      ["c", "compensated", null],
    ]);
  });

  describe("rejects a malformed saga before any step runs", () => {
    const cases: Array<[string, (log: CallLog) => SagaStep[]]> = [
      ["no steps", () => []],
      ["a duplicate name", (log) => [compensatable(log, "a"), compensatable(log, "a")]],
      ["a compensatable step after the pivot", (log) => [{ kind: "pivot", name: "p", action: log.ok("p") }, compensatable(log, "a")]],
      ["a pivot after a retryable step", (log) => [
        { kind: "retryable", name: "r", action: log.ok("r"), retry: NO_PAUSE },
        { kind: "pivot", name: "p", action: log.ok("p") },
      ]],
      ["two pivots", (log) => [{ kind: "pivot", name: "p", action: log.ok("p") }, { kind: "pivot", name: "q", action: log.ok("q") }]],
      ["a retryable step with no retry delays", (log) => [{ kind: "retryable", name: "r", action: log.ok("r"), retry: { delaysMs: [] } }]],
      ["a negative retry delay", (log) => [{ kind: "pivot", name: "p", action: log.ok("p"), retry: { delaysMs: [-1] } }]],
    ];
    for (const [label, steps] of cases) {
      it(label, async () => {
        const log = new CallLog();
        await expect(new SagaRunner(NO_PAUSE).run("work:1", steps(log))).rejects.toBeInstanceOf(SagaShapeError);
        expect(log.calls).toEqual([]);
      });
    }
  });
});

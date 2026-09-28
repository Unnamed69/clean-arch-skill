/**
 * CA-23 (c): the exported name fits the interfaces row, but a top-level type (exported or not)
 * ends in a banned suffix — a loop that fires a use case is a *Timer/*Consumer.
 */
interface SweepScheduler {
  start(): void;
}

export interface SweepHandler {
  scheduler(): SweepScheduler;
}

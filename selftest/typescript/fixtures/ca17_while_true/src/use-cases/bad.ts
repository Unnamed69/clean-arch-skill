export class BadDriver {
  async run(): Promise<void> {
    while (true) {
      // no break, and the body waits — an unbounded scheduling loop that belongs in
      // infrastructure/, not use-cases/
      await Promise.resolve();
    }
  }
}

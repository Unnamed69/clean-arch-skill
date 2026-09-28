export class BadTimer {
  async run(): Promise<void> {
    while (true) {
      // no break, and the body waits — an unbounded scheduling loop that belongs in a
      // *Timer in interfaces/scheduling/, not use-cases/
      await Promise.resolve();
    }
  }
}

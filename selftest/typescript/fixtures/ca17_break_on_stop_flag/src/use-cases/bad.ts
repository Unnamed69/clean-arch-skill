/**
 * CA-17 D correction: a `break` on a stop flag no longer exempts an infinite-form loop whose body
 * waits — a daemon that stops eventually is still a daemon; the timer/wait belongs to a
 * *Timer in interfaces/scheduling/, not to a use case.
 */
export class PollingDaemon {
  async run(stopRequested: () => boolean): Promise<void> {
    while (true) {
      if (stopRequested()) {
        break;
      }
      await Promise.resolve();
    }
  }
}

export class BadDriver {
  run(): void {
    while (true) {
      // no break: unbounded scheduling loop that belongs in infrastructure/, not use-cases/
    }
  }
}

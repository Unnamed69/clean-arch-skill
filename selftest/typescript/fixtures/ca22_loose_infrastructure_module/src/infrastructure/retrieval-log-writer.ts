/**
 * CA-22: a loose module at the infrastructure root — not a provider, not a repository, not the
 * settings module — sits outside every import contract that keys off those sub-dirs.
 */
export class RetrievalLogWriter {
  constructor(private readonly sink: { write(line: string): void }) {}

  append(line: string): void {
    this.sink.write(line);
  }
}

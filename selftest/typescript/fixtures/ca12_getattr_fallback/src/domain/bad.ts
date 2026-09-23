export class BadReader {
  read(x: unknown): string {
    return (x as any).mode ?? "unknown";
  }
}

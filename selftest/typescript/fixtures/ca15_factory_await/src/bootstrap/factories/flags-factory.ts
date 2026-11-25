export class FlagsFactory {
  constructor(private readonly source: { read: () => Promise<string> }) {}

  reader(): { current: () => Promise<string> } {
    return { current: async () => await this.source.read() };
  }
}

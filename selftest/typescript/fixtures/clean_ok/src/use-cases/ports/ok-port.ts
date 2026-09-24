export interface OkRecord {
  readonly id: string;
}

export interface OkPort {
  save(record: OkRecord): Promise<void>;
}

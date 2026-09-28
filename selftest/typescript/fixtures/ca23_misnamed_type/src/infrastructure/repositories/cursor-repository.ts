/**
 * CA-23 (b): placed by the repositories row, but the exported name is not a *Repository.
 * `Row` is not exported, so its name is not checked against the row's classNames.
 */
interface Row {
  readonly offset: number;
}

export interface CursorStore {
  read(): Row;
}

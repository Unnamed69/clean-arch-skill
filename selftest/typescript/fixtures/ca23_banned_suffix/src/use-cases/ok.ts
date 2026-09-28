export interface OkDto {
  readonly value: number;
}

/**
 * CA-17: a synchronous infinite-form loop with no wait (a greedy match/scan loop) stays legal
 * regardless of whether it has a `break` — it is a parse loop, not a trigger.
 */
export class TokenScanner {
  scan(input: string): number {
    let index = 0;
    while (true) {
      if (index >= input.length || input[index] === " ") {
        break;
      }
      index += 1;
    }
    return index;
  }
}

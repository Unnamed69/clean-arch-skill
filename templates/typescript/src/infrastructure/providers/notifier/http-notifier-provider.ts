/**
 * Provider (ring 3): owns a `fetch`-based HTTP client and is the sole reader of `notifierUrl`
 * (CA-07, CA-08). Only constructed when `Env.notificationsEnabled` is true — see
 * `ContainerBuilder` — so the default template boots and runs its gate with no live service and
 * no network access at all.
 *
 * `client` is undefined until `open()` runs; `infrastructure/` is exempt from CA-13's
 * no-nullable-collaborator rule (an adapter's own injectable seam over a surface it does not
 * own).
 */
import type { Env } from "../../env";

export type FetchLike = typeof fetch;

export class HttpNotifierProvider {
  private readonly baseUrl: string;
  private readonly fetchImpl: FetchLike;
  private client: FetchLike | undefined;

  constructor(env: Env, fetchImpl: FetchLike = fetch) {
    this.baseUrl = env.notifierUrl;
    this.fetchImpl = fetchImpl;
  }

  async open(): Promise<void> {
    this.client = this.fetchImpl;
  }

  async close(): Promise<void> {
    this.client = undefined;
  }

  async postNotification(payload: Record<string, unknown>): Promise<Response> {
    if (!this.client) {
      throw new Error("postNotification called before open()");
    }
    return this.client(`${this.baseUrl}/notifications`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(payload),
    });
  }
}

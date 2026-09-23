/**
 * Port (ring 2): a switchable feature (send a notification after a greeting is created) — plus
 * its Null Object.
 *
 * CA-13: a use case may not carry `notifier?: Notifier` and branch on it. The one flag read
 * (`Env.notificationsEnabled`) lives in `ContainerBuilder`'s wiring, which hands over either
 * `HttpNotifierRepository` or `NoNotifier` — every caller sees a `Notifier` and nothing else.
 *
 * `NotificationResult` is a named record (CA-11): `notify` never returns a bare boolean/tuple, so
 * "delivered" and "why" cannot be swapped past each other silently.
 */
import type { StoredGreeting } from "./greeting-store";

export interface NotificationResult {
  readonly delivered: boolean;
  readonly detail: string;
}

export interface Notifier {
  notify(greeting: StoredGreeting): Promise<NotificationResult>;
}

const NOT_CONFIGURED_DETAIL = "notifications disabled";

/**
 * The flag-off path. No fields at all: nothing to inject into a thing that does nothing, so it
 * needs no constructor — same as its interface's other implementations under CA-05.
 */
export class NoNotifier implements Notifier {
  async notify(_greeting: StoredGreeting): Promise<NotificationResult> {
    return { delivered: false, detail: NOT_CONFIGURED_DETAIL };
  }
}

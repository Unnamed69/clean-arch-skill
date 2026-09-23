/**
 * Repository (ring 3): implements `Notifier` over `HttpNotifierProvider`. Maps the transport
 * response to the named `NotificationResult` (CA-11) — no bare boolean crosses the port.
 */
import type { StoredGreeting } from "../../../use-cases/ports/greeting-store";
import type { NotificationResult, Notifier } from "../../../use-cases/ports/notifier";
import type { HttpNotifierProvider } from "../../providers/notifier/http-notifier-provider";

export class HttpNotifierRepository implements Notifier {
  constructor(private readonly provider: HttpNotifierProvider) {}

  async notify(greeting: StoredGreeting): Promise<NotificationResult> {
    const response = await this.provider.postNotification({ id: greeting.id, message: greeting.message });
    return { delivered: response.status < 300, detail: `status=${response.status}` };
  }
}

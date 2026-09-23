/** What the handler gets back (ring 2 `dto/`) — never the domain entity itself (CA-04). */
export interface GreetingResponse {
  readonly id: string;
  readonly message: string;
  readonly notified: boolean;
}

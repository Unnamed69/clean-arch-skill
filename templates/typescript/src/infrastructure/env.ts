/**
 * Settings (TS idiom: a zod-parsed env object): loaded once by `src/main.ts`, read only here
 * (this module), by providers, and by the composition root (CA-08). No other ring imports this
 * module — the layers contract enforces it (`Config.settingsFile` in `arch-checks.ts`).
 *
 * CA-06/CA-05: parsing lives inside a CONSTRUCTOR (`new Env()`), not a free `loadEnv()` function —
 * a settings class is declarative under CA-05 (it takes the raw process env and immediately
 * freezes into readonly fields, nothing to inject), and `main.ts` is the one place that builds it.
 */
import { z } from "zod";

const envSchema = z.object({
  PORT: z.coerce.number().int().positive().default(8000),
  LOG_LEVEL: z.string().default("info"),
  STORE_CAPACITY: z.coerce.number().int().positive().default(1000),
  GREETING_MAX_NAME_LENGTH: z.coerce.number().int().positive().default(80),
  NOTIFICATIONS_ENABLED: z
    .string()
    .default("false")
    .transform((v) => v === "true" || v === "1"),
  NOTIFIER_URL: z.string().default("http://localhost:9999"),
});

export class Env {
  readonly port: number;
  readonly logLevel: string;
  readonly storeCapacity: number;
  readonly greetingMaxNameLength: number;
  readonly notificationsEnabled: boolean;
  readonly notifierUrl: string;

  constructor(source: NodeJS.ProcessEnv = process.env) {
    const parsed = envSchema.parse(source);
    this.port = parsed.PORT;
    this.logLevel = parsed.LOG_LEVEL;
    this.storeCapacity = parsed.STORE_CAPACITY;
    this.greetingMaxNameLength = parsed.GREETING_MAX_NAME_LENGTH;
    this.notificationsEnabled = parsed.NOTIFICATIONS_ENABLED;
    this.notifierUrl = parsed.NOTIFIER_URL;
  }
}

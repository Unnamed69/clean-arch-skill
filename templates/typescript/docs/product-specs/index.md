# Product specs

What the service does, feature by feature. One row per feature (a `src/use-cases/<feature>/`
folder); a spec doc only when the row is not enough.

| Feature | What it does (one line) | Code | Entry points | Spec |
|---|---|---|---|---|
| greetings | renders a greeting for a name, stores it, notifies when notifications are on | `src/use-cases/greetings/` | `POST /greetings` (`GreetingHandler`) | — |

Shape of a spec doc: purpose, actors, flows (happy + failure), invariants, entry points, data owned,
open questions.

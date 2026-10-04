# Security

## Model

- Trust boundaries: the example service has no authentication; every route is public.
- Secrets: none; settings come from the environment and are read only in the settings module, providers and bootstrap (CA-08).
- Sensitive data: none held; greetings live in an in-memory store.

## Findings

Known defects, carried over or found later. A refactor freezes behaviour, so it RECORDS a finding
here (route or file, the missing check, the evidence) and never fixes it in a refactor commit; the
fix is a separate, user-approved change that updates the row.

| Id | Found (date, by) | Where | Missing check / defect | Evidence | Severity | Status |
|---|---|---|---|---|---|---|

None yet.

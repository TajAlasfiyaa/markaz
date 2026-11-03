# 2. Postgres for data, sessions and jobs

Status: accepted

## Context

The app needs relational data, whatsmeow's key store, scheduled work with
retries, and later a lock so one process owns each WhatsApp number.

## Decision

Use one Postgres database for all of it:

- app tables in `public`, migrated by goose from embedded SQL files;
- whatsmeow's tables in their own `whatsmeow` schema (via `search_path`);
- jobs on River, which stores its queue in Postgres;
- per-number leases as columns on `devices`.

No Redis.

## Consequences

- One thing to run, back up and monitor.
- Jobs are inserted in the same transaction as the data they act on.
- If job volume ever outgrows Postgres, River's queue is the part to revisit.

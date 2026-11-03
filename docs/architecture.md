# Architecture

One Go binary runs everything for now: the HTTP API, every WhatsApp
connection, and the background jobs. Postgres holds all state, including
whatsmeow's keys and the job queue.

```
browser ──► httpapi ──► account, wa.DeviceStore ──► Postgres (public schema)
                │
                └─► wa.Manager ──► whatsmeow clients ──► WhatsApp
                         │                │
                         │                └─► Postgres (whatsmeow schema)
                         └─► Handler (bot logic, not built yet)

jobs (River) ──► Postgres (river_* tables)
```

## Packages

- **`internal/wa`** is the only package that imports whatsmeow. The rest of
  the app sees `Manager.Pair`, `Manager.SendText` and the `Handler` interface.
  This boundary is what lets the WhatsApp side move to its own process later
  (see [decision 3](decisions/0003-one-process-first.md)).
- **`internal/account`** owns tenants, users and sessions. Session tokens are
  random; only their SHA-256 is stored.
- **`internal/httpapi`** is thin: decode, call a store or the manager, encode.
- **`internal/jobs`** registers River workers and periodic jobs.

## Rules that hold everywhere

- Every tenant-owned table has `tenant_id`, and every query that reads tenant
  data filters on it. Stores take the tenant id as an argument; handlers take
  it from the signed-in user, never from the request.
- Writes to `/api` must be `application/json`. With `SameSite=Lax` cookies this
  is the CSRF defence.
- Each WhatsApp number has a lease (`devices.lease_owner`). A process connects
  a number only while it holds the lease, so two processes never open the same
  session.

## WhatsApp handling

- **Sending** goes through a per-number `Pacer`: a random gap between sends and
  a cap per minute, then a typing indicator sized to the text.
- **Bot vs staff**: the bot records each message id before sending. An outgoing
  message whose id is not recorded was typed on the phone, so `Handler.HandleStaffReply`
  fires and the bot can step aside in that chat.
- **Reconnects**: incoming messages are de-duplicated by id, and ones older than
  `MARKAZ_WA_OFFLINE_WINDOW` are left for a person instead of answered late.
- **History sync** is not downloaded; linking an old number would otherwise pull
  years of chats.
- **Cooldown**: a newly linked number gets `cooldown_until`; bulk sending must
  respect it.

## Data model

The schema in `internal/platform/db/migrations` already covers the whole MVP
(courses, registrations, files, conversations, scheduled messages, plans),
following the data model in the planning doc. Tables the code does not use yet
are there so the first feature migrations stay small.

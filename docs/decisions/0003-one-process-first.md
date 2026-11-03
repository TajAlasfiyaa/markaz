# 3. One process first, split the WhatsApp side later

Status: accepted

## Context

Each whatsmeow client is a goroutine and a websocket, a few MB each, so one
process can hold hundreds of numbers. But restarting the process to deploy an
API change drops every WhatsApp connection at once, and frequent reconnects
look bad to WhatsApp.

## Decision

Run the API, the WhatsApp connections and the jobs in one binary for the MVP.
Keep all whatsmeow code inside `internal/wa`, behind `Manager` and `Handler`,
and give each number a lease in Postgres from day one.

## Consequences

- Simple to run and deploy now.
- Deploys reconnect every number. Acceptable with few centers.
- When deploys become frequent (around 15–20 centers), move `wa.Manager` into
  its own long-lived process. The lease already stops two processes from
  holding the same number; what is left is a channel between the processes.

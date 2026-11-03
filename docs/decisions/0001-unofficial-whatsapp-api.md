# 1. Use whatsmeow, not the WhatsApp Cloud API

Status: accepted

## Context

Two of the three planned features send messages to groups (scheduled course
messages, bulk posting). The official Cloud API cannot send to groups. It also
needs Meta approval and pre-approved templates.

## Decision

Connect through whatsmeow, an unofficial client that links as a WhatsApp Web
device. Each center links its own numbers.

## Consequences

- Group sending works, at no per-message cost.
- It breaks WhatsApp's terms. A ban hits the center's number, not us. The terms
  of service say this plainly and the center accepts it at signup.
- Sending is always paced, and there is no "fast mode" a center could turn on:
  all centers share the server's IP, so one center's ban would hurt the rest.
- A center can link a separate marketing number, so a ban on it never stops
  registrations.
- whatsmeow must be kept up to date as WhatsApp changes its protocol.

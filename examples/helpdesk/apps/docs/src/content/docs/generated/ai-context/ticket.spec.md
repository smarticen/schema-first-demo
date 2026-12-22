---
title: "AI Spec: ticket.spec"
description: "Generated concise context for Vibe Coding"
---

# AI Context Pack: ticket.v1.TicketService

> Auto-generated concise contract for Vibe Coding. Read this file before editing business logic.

## Ownership & Allowed Edit Paths
- **ALLOWED (Backend)**: `backend/internal/biz/ticket/*.go`
- **ALLOWED (Frontend)**: `apps/web/src/features/ticket/*.tsx`
- **READ-ONLY (Never Edit)**: `gen/**`
- **Verify Command**: `sf verify`

## Go Interface to Implement
Implement `TicketUsecase` from package `gen/go/sf/ticket/v1`:
```go
GetPublicStatus(ctx context.Context, req *GetPublicStatusRequest) (*GetPublicStatusResponse, error)
CreateTicket(ctx context.Context, req *CreateTicketRequest) (*CreateTicketResponse, error)
GetTicket(ctx context.Context, req *GetTicketRequest) (*GetTicketResponse, error)
ListTickets(ctx context.Context, req *ListTicketsRequest) (*ListTicketsResponse, error)
TransitionTicket(ctx context.Context, req *TransitionTicketRequest) (*TransitionTicketResponse, error)
AddComment(ctx context.Context, req *AddCommentRequest) (*AddCommentResponse, error)
```

## Already Handled by Generated Layer (DO NOT RE-IMPLEMENT)
- Request validation (`buf.validate` / CEL)
- Authentication & RBAC permission checks
- Token-bucket rate limiting (`golang.org/x/time/rate`), idempotency replay, LRU+singleflight caching
- PII log masking & structured audit logging
- Typed error -> ConnectRPC v2 / HTTP status mapping

## Method Implementation Hints
### `GetPublicStatus`
- **Hint**: Return aggregate open/in-progress/resolved counts with no PII.
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`

### `CreateTicket`
- **Hint**: Persist ticket with status OPEN and emit TicketOpenedEvent.
- **Must emit**: `ticket.v1.TicketOpenedEvent`
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`

### `GetTicket`
- **Hint**: Return TICKET_ERROR_CODE_NOT_FOUND when missing; hydrate comments from ticket_comments.
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`

### `ListTickets`
- **Hint**: Return newest tickets first; filter by status when provided.
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`

### `TransitionTicket`
- **Hint**: Allow only forward transitions OPEN->IN_PROGRESS->RESOLVED->CLOSED; otherwise return TICKET_ERROR_CODE_INVALID_TRANSITION. Emit TicketResolvedEvent when reaching RESOLVED.
- **Must emit**: `ticket.v1.TicketResolvedEvent`
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`

### `AddComment`
- **Hint**: Verify ticket exists and invalidate GetTicket cache after inserting comment.
- **Allowed dependencies**: `db:tickets`, `db:ticket_comments`


---
title: "AI Spec: user.spec"
description: "Generated concise context for Vibe Coding"
---

# AI Context Pack: user.v1.UserService

> Auto-generated concise contract for Vibe Coding. Read this file before editing business logic.

## Ownership & Allowed Edit Paths
- **ALLOWED (Backend)**: `backend/internal/biz/user/*.go`
- **ALLOWED (Frontend)**: `apps/web/src/features/user/*.tsx`
- **READ-ONLY (Never Edit)**: `gen/**`
- **Verify Command**: `sf verify`

## Go Interface to Implement
Implement `UserUsecase` from package `gen/go/sf/user/v1`:
```go
CreateUser(ctx context.Context, req *CreateUserRequest) (*CreateUserResponse, error)
GetUser(ctx context.Context, req *GetUserRequest) (*GetUserResponse, error)
ListUsers(ctx context.Context, req *ListUsersRequest) (*ListUsersResponse, error)
```

## Already Handled by Generated Layer (DO NOT RE-IMPLEMENT)
- Request validation (`buf.validate` / CEL)
- Authentication & RBAC permission checks
- Token-bucket rate limiting (`golang.org/x/time/rate`), idempotency replay, LRU+singleflight caching
- PII log masking & structured audit logging
- Typed error -> ConnectRPC v2 / HTTP status mapping

## Method Implementation Hints
### `CreateUser`
- **Hint**: Check email uniqueness via GetUserByEmail before inserting; map conflicts to USER_ERROR_CODE_EMAIL_TAKEN.
- **Must emit**: `user.v1.UserCreatedEvent`
- **Allowed dependencies**: `db:users`

### `GetUser`
- **Hint**: Return USER_ERROR_CODE_NOT_FOUND when the user ID does not exist in storage.
- **Allowed dependencies**: `db:users`

### `ListUsers`
- **Hint**: Default page_size to 20 when omitted; return users ordered by created_at DESC.
- **Allowed dependencies**: `db:users`


# Web application

- Treat Protobuf as the source for request types and validation. Use Protobuf-ES, Connect and the generated descriptors. Keep `src/gen/` and `server/gen/` untouched.
- Use React, TanStack Query, Tailwind CSS and accessible Radix or shadcn/ui components. Keep interactions keyboard-accessible. Verify loading, validation, failure and empty states at desktop and mobile widths.
- Keep application-specific logic in `src/` and, when present, `server/handlers/` or `server/cells/`. Never put secrets in frontend bundles. Honor request cancellation and bound asynchronous work.
- Run `sf verify` from the project root before delivery. Check real browser interactions for UI changes.

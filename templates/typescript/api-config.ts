const list = (value?: string) =>
  value
    ?.split(",")
    .map((item) => item.trim())
    .filter(Boolean) ?? [];

// For production identity providers, replace the single bearer token with
// an authenticate(ctx) callback returning a principal for the request.
export const config = {
  database: process.env.SF_DATABASE || "../data/resources.db",
  token: process.env.SF_API_TOKEN,
  permissions: list(process.env.SF_API_PERMISSIONS),
  roles: list(process.env.SF_API_ROLES),
  scopes: list(process.env.SF_API_SCOPES),
};

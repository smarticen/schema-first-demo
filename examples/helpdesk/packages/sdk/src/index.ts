import createClient from "openapi-fetch";
import type { paths, components } from "../../../gen/ts/sf/schema";
import { DEMO_ROLE_PERMISSIONS, type Permission } from "../../../gen/ts/sf/permissions";
export * from "../../../gen/ts/sf/permissions";
export type DemoRole = keyof typeof DEMO_ROLE_PERMISSIONS;
export const roleHasPermission = (role: DemoRole, permission: Permission) =>
  DEMO_ROLE_PERMISSIONS[role].includes(permission);

export function apiFor(role: DemoRole) {
  const client = createClient<paths>({
    baseUrl: "/api-proxy",
    headers: { "X-Demo-Role": role, "X-Demo-User-Id": "web-" + role },
  });
  const page = { params: { query: { "page.pageSize": 20 } } };
  return {
    getPublicStatus: async () => {
      const { data, response } = await client.GET("/v1/status");
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    listTickets: async () => {
      const { data, response } = await client.GET("/v1/tickets", page);
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    createTicket: async (body: components["schemas"]["ticket.v1.CreateTicketRequest"]) => {
      const { data, response } = await client.POST("/v1/tickets", { body });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    transitionTicket: async (body: components["schemas"]["ticket.v1.TransitionTicketRequest"]) => {
      const { data, response } = await client.POST("/v1/tickets/{ticketId}/transition", { body, params: { path: { ticketId: body.ticketId! } } });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    addComment: async (body: components["schemas"]["ticket.v1.AddCommentRequest"]) => {
      const { data, response } = await client.POST("/v1/tickets/{ticketId}/comments", { body, params: { path: { ticketId: body.ticketId! } } });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
  };
}

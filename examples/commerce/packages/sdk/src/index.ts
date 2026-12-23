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
    listOrders: async () => {
      const { data, response } = await client.GET("/v1/orders", page);
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    listUsers: async () => {
      const { data, response } = await client.GET("/v1/users", page);
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    createOrder: async (body: components["schemas"]["order.v1.CreateOrderRequest"]) => {
      const { data, response } = await client.POST("/v1/orders", { body });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    createUser: async (body: components["schemas"]["user.v1.CreateUserRequest"]) => {
      const { data, response } = await client.POST("/v1/users", { body });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
    cancelOrder: async (body: components["schemas"]["order.v1.CancelOrderRequest"]) => {
      const { data, response } = await client.POST("/v1/orders/{orderId}/cancel", { body, params: { path: { orderId: body.orderId! } } });
      if (!data) throw new Error(response.headers.get("X-Error-Code") ?? "HTTP " + response.status);
      return data;
    },
  };
}

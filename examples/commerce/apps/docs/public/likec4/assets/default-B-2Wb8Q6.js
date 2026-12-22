var e=e=>{switch(e){case`generated_topology`:return`direction: down

"Web": {
  label: "Commerce Console (React + Vite)"
}
"Gateway": {
  label: "Connect + Vanguard Gateway"

  "Order_v1_orderservice": {
    label: "OrderService"
  }
  "User_v1_userservice": {
    label: "UserService"
  }
}
"Db_order_items": {
  label: "db:order_items"
  shape: stored_data
}
"Db_orders": {
  label: "db:orders"
  shape: stored_data
}
"Bus": {
  label: "Domain Event Bus"
  shape: queue
}
"Db_users": {
  label: "db:users"
  shape: stored_data
}

"Gateway"."Order_v1_orderservice" -> "Gateway"."User_v1_userservice": "InternalClient (in-proc / RPC)"
"Gateway"."Order_v1_orderservice" -> "Bus": "[...]"
"Gateway"."User_v1_userservice" -> "Bus": "emits UserCreatedEvent"
"Gateway"."Order_v1_orderservice" -> "Db_order_items": "sqlc compiled queries"
"Gateway"."Order_v1_orderservice" -> "Db_orders": "sqlc compiled queries"
"Gateway"."User_v1_userservice" -> "Db_users": "sqlc compiled queries"
"Web" -> "Gateway": "ConnectRPC / REST + Protovalidate"
`;case`index`:return`direction: down

"User": {
  label: "Operator"
  shape: c4-person
}
"Web": {
  label: "Commerce Console (React + Vite)"
}
"Docs": {
  label: "Commerce Docs (Astro Starlight)"
}
"Gateway": {
  label: "Connect + Vanguard Gateway"
}
"Db_order_items": {
  label: "db:order_items"
  shape: stored_data
}
"Db_orders": {
  label: "db:orders"
  shape: stored_data
}
"Db_users": {
  label: "db:users"
  shape: stored_data
}
"Bus": {
  label: "Domain Event Bus"
  shape: queue
}

"Gateway" -> "Db_order_items": "sqlc compiled queries"
"Gateway" -> "Db_orders": "sqlc compiled queries"
"Gateway" -> "Db_users": "sqlc compiled queries"
"Gateway" -> "Bus": "[...]"
"Web" -> "Gateway": "ConnectRPC / REST + Protovalidate"
"Docs" -> "Gateway": "Scalar Try-It-Out REST calls"
"User" -> "Web": "Manages users & orders"
"User" -> "Docs": "Explores API & architecture docs"
`;default:throw Error(`Unknown viewId: `+e)}};export{e as d2Source};
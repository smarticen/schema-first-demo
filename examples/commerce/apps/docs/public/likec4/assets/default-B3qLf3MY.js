var e=e=>{switch(e){case`generated_topology`:return`---
title: "Generated Service Topology"
---
graph TB
  Web@{ shape: rounded, label: "Commerce Console (React + Vite)" }
  subgraph Gateway["\`Connect + Vanguard Gateway\`"]
    Gateway.Order_v1_orderservice@{ shape: rectangle, label: "OrderService" }
    Gateway.User_v1_userservice@{ shape: rectangle, label: "UserService" }
  end
  Db_order_items@{ shape: disk, label: "db:order_items" }
  Db_orders@{ shape: disk, label: "db:orders" }
  Bus@{ shape: horizontal-cylinder, label: "Domain Event Bus" }
  Db_users@{ shape: disk, label: "db:users" }
  Gateway.Order_v1_orderservice -. "\`InternalClient (in-proc / RPC)\`" .-> Gateway.User_v1_userservice
  Gateway.Order_v1_orderservice -. "\`[...]\`" .-> Bus
  Gateway.User_v1_userservice -. "\`emits UserCreatedEvent\`" .-> Bus
  Gateway.Order_v1_orderservice -. "\`sqlc compiled queries\`" .-> Db_order_items
  Gateway.Order_v1_orderservice -. "\`sqlc compiled queries\`" .-> Db_orders
  Gateway.User_v1_userservice -. "\`sqlc compiled queries\`" .-> Db_users
  Web -. "\`ConnectRPC / REST + Protovalidate\`" .-> Gateway
  classDef sky fill:#0284c7,stroke:#0369a1,color:#f0f9ff
  class Web sky
  classDef green fill:#428a4f,stroke:#2d5d39,color:#f8fafc
  class Gateway.Order_v1_orderservice,Gateway.User_v1_userservice green
  classDef amber fill:#A35829,stroke:#7E451D,color:#FFE0C2
  class Db_order_items,Db_orders,Db_users amber
  classDef muted fill:#64748b,stroke:#475569,color:#f8fafc
  class Bus muted
  linkStyle 0,1,2,3,4,5,6 stroke:#8D8D8D,stroke-dasharray:8 4
`;case`index`:return`---
title: "Commerce System Context"
---
graph TB
  User@{ icon: "fa:user", shape: rounded, label: "Operator" }
  Web@{ shape: rounded, label: "Commerce Console (React + Vite)" }
  Docs@{ shape: rounded, label: "Commerce Docs (Astro Starlight)" }
  Gateway@{ shape: rectangle, label: "Connect + Vanguard Gateway" }
  Db_order_items@{ shape: disk, label: "db:order_items" }
  Db_orders@{ shape: disk, label: "db:orders" }
  Db_users@{ shape: disk, label: "db:users" }
  Bus@{ shape: horizontal-cylinder, label: "Domain Event Bus" }
  Gateway -. "\`sqlc compiled queries\`" .-> Db_order_items
  Gateway -. "\`sqlc compiled queries\`" .-> Db_orders
  Gateway -. "\`sqlc compiled queries\`" .-> Db_users
  Gateway -. "\`[...]\`" .-> Bus
  Web -. "\`ConnectRPC / REST + Protovalidate\`" .-> Gateway
  Docs -. "\`Scalar Try-It-Out REST calls\`" .-> Gateway
  User -. "\`Manages users & orders\`" .-> Web
  User -. "\`Explores API & architecture docs\`" .-> Docs
  classDef sky fill:#0284c7,stroke:#0369a1,color:#f0f9ff
  class Web sky
  classDef indigo fill:#6366f1,stroke:#4f46e5,color:#eef2ff
  class Docs indigo
  classDef green fill:#428a4f,stroke:#2d5d39,color:#f8fafc
  class Gateway green
  classDef amber fill:#A35829,stroke:#7E451D,color:#FFE0C2
  class Db_order_items,Db_orders,Db_users amber
  classDef muted fill:#64748b,stroke:#475569,color:#f8fafc
  class Bus muted
  linkStyle 0,1,2,3,4,5,6,7 stroke:#8D8D8D,stroke-dasharray:8 4
`;default:throw Error(`Unknown viewId: `+e)}};export{e as mmdSource};
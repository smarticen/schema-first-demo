var e=e=>{switch(e){case`generated_topology`:return`---
title: "Generated Service Topology"
---
graph TB
  Web@{ shape: rounded, label: "Helpdesk Board (React + Vite)" }
  subgraph Gateway["\`Connect + Vanguard Gateway\`"]
    Gateway.Ticket_v1_ticketservice@{ shape: rectangle, label: "TicketService" }
  end
  Bus@{ shape: horizontal-cylinder, label: "Domain Event Bus" }
  Db_ticket_comments@{ shape: disk, label: "db:ticket_comments" }
  Db_tickets@{ shape: disk, label: "db:tickets" }
  Gateway.Ticket_v1_ticketservice -. "\`[...]\`" .-> Bus
  Gateway.Ticket_v1_ticketservice -. "\`sqlc compiled queries\`" .-> Db_ticket_comments
  Gateway.Ticket_v1_ticketservice -. "\`sqlc compiled queries\`" .-> Db_tickets
  Web -. "\`ConnectRPC / REST + Protovalidate\`" .-> Gateway
  classDef sky fill:#0284c7,stroke:#0369a1,color:#f0f9ff
  class Web sky
  classDef green fill:#428a4f,stroke:#2d5d39,color:#f8fafc
  class Gateway.Ticket_v1_ticketservice green
  classDef muted fill:#64748b,stroke:#475569,color:#f8fafc
  class Bus muted
  classDef amber fill:#A35829,stroke:#7E451D,color:#FFE0C2
  class Db_ticket_comments,Db_tickets amber
  linkStyle 0,1,2,3 stroke:#8D8D8D,stroke-dasharray:8 4
`;case`index`:return`---
title: "Helpdesk System Context"
---
graph TB
  Agent@{ icon: "fa:user", shape: rounded, label: "Support Agent" }
  Web@{ shape: rounded, label: "Helpdesk Board (React + Vite)" }
  Docs@{ shape: rounded, label: "Helpdesk Docs (Astro Starlight)" }
  Gateway@{ shape: rectangle, label: "Connect + Vanguard Gateway" }
  Db_ticket_comments@{ shape: disk, label: "db:ticket_comments" }
  Db_tickets@{ shape: disk, label: "db:tickets" }
  Bus@{ shape: horizontal-cylinder, label: "Domain Event Bus" }
  Gateway -. "\`sqlc compiled queries\`" .-> Db_ticket_comments
  Gateway -. "\`sqlc compiled queries\`" .-> Db_tickets
  Gateway -. "\`[...]\`" .-> Bus
  Web -. "\`ConnectRPC / REST + Protovalidate\`" .-> Gateway
  Docs -. "\`Scalar Try-It-Out REST calls\`" .-> Gateway
  Agent -. "\`Triages tickets & replies\`" .-> Web
  Agent -. "\`Reads API & schema specs\`" .-> Docs
  classDef sky fill:#0284c7,stroke:#0369a1,color:#f0f9ff
  class Web sky
  classDef indigo fill:#6366f1,stroke:#4f46e5,color:#eef2ff
  class Docs indigo
  classDef green fill:#428a4f,stroke:#2d5d39,color:#f8fafc
  class Gateway green
  classDef amber fill:#A35829,stroke:#7E451D,color:#FFE0C2
  class Db_ticket_comments,Db_tickets amber
  classDef muted fill:#64748b,stroke:#475569,color:#f8fafc
  class Bus muted
  linkStyle 0,1,2,3,4,5,6 stroke:#8D8D8D,stroke-dasharray:8 4
`;default:throw Error(`Unknown viewId: `+e)}};export{e as mmdSource};
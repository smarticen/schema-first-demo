var e=e=>{switch(e){case`generated_topology`:return`@startuml
title "Generated Service Topology"
top to bottom direction

hide stereotype
skinparam ranksep 60
skinparam nodesep 30
skinparam {
  arrowFontSize 10
  defaultTextAlignment center
  wrapWidth 200
  maxMessageSize 100
  shadowing false
}

skinparam rectangle<<Web>>{
  BackgroundColor #0284c7
  FontColor #f0f9ff
  BorderColor #0369a1
}
skinparam rectangle<<GatewayTicket_v1_ticketservice>>{
  BackgroundColor #428a4f
  FontColor #f8fafc
  BorderColor #2d5d39
}
skinparam queue<<Bus>>{
  BackgroundColor #64748b
  FontColor #f8fafc
  BorderColor #475569
}
skinparam database<<Db_ticket_comments>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam database<<Db_tickets>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
rectangle "==Helpdesk Board (React + Vite)\\n<size:10>[React 19, TypeScript, Connect-Query]</size>\\n\\nType-safe ticket console built on @sf/runtime and generated @helpdesk/sdk" <<Web>> as Web
rectangle "Connect + Vanguard Gateway" <<Gateway>> as Gateway {
  skinparam RectangleBorderColor<<Gateway>> #428a4f
  skinparam RectangleFontColor<<Gateway>> #428a4f
  skinparam RectangleBorderStyle<<Gateway>> dashed

  rectangle "==TicketService\\n<size:10>[Go Usecase | domain: support | unit: monolith]</size>\\n\\n客户工单生命周期与公开服务状态查询服务" <<GatewayTicket_v1_ticketservice>> as GatewayTicket_v1_ticketservice
}
queue "==Domain Event Bus\\n<size:10>[runtime/go/events]</size>\\n\\nIn-process bus locally; swappable in runtime/go/events" <<Bus>> as Bus
database "==db:ticket_comments\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable ticket_comments managed by Atlas migrations and sqlc" <<Db_ticket_comments>> as Db_ticket_comments
database "==db:tickets\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable tickets managed by Atlas migrations and sqlc" <<Db_tickets>> as Db_tickets

GatewayTicket_v1_ticketservice .[#8D8D8D,thickness=2].> Bus : <color:#8D8D8D>[...]
GatewayTicket_v1_ticketservice .[#8D8D8D,thickness=2].> Db_ticket_comments : <color:#8D8D8D>sqlc compiled queries
GatewayTicket_v1_ticketservice .[#8D8D8D,thickness=2].> Db_tickets : <color:#8D8D8D>sqlc compiled queries
Web .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>ConnectRPC / REST + Protovalidate
@enduml
`;case`index`:return`@startuml
title "Helpdesk System Context"
top to bottom direction

hide stereotype
skinparam ranksep 60
skinparam nodesep 30
skinparam {
  arrowFontSize 10
  defaultTextAlignment center
  wrapWidth 200
  maxMessageSize 100
  shadowing false
}

skinparam person<<Agent>>{
  BackgroundColor #64748b
  FontColor #f8fafc
  BorderColor #475569
}
skinparam rectangle<<Web>>{
  BackgroundColor #0284c7
  FontColor #f0f9ff
  BorderColor #0369a1
}
skinparam rectangle<<Docs>>{
  BackgroundColor #6366f1
  FontColor #eef2ff
  BorderColor #4f46e5
}
skinparam rectangle<<Gateway>>{
  BackgroundColor #428a4f
  FontColor #f8fafc
  BorderColor #2d5d39
}
skinparam database<<Db_ticket_comments>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam database<<Db_tickets>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam queue<<Bus>>{
  BackgroundColor #64748b
  FontColor #f8fafc
  BorderColor #475569
}
person "==Support Agent\\n\\nTriages and resolves tickets via Helpdesk console" <<Agent>> as Agent
rectangle "==Helpdesk Board (React + Vite)\\n<size:10>[React 19, TypeScript, Connect-Query]</size>\\n\\nType-safe ticket console built on @sf/runtime and generated @helpdesk/sdk" <<Web>> as Web
rectangle "==Helpdesk Docs (Astro Starlight)\\n<size:10>[Astro Starlight, Scalar, LikeC4]</size>\\n\\nScalar OpenAPI 3.1, LikeC4 views, tbls ERD, specs, and AI Context" <<Docs>> as Docs
rectangle "==Connect + Vanguard Gateway\\n<size:10>[Go, connect-go v2, vanguard]</size>\\n\\nExposes ConnectRPC v2, gRPC, gRPC-Web, and REST/JSON on :8081" <<Gateway>> as Gateway
database "==db:ticket_comments\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable ticket_comments managed by Atlas migrations and sqlc" <<Db_ticket_comments>> as Db_ticket_comments
database "==db:tickets\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable tickets managed by Atlas migrations and sqlc" <<Db_tickets>> as Db_tickets
queue "==Domain Event Bus\\n<size:10>[runtime/go/events]</size>\\n\\nIn-process bus locally; swappable in runtime/go/events" <<Bus>> as Bus

Gateway .[#8D8D8D,thickness=2].> Db_ticket_comments : <color:#8D8D8D>sqlc compiled queries
Gateway .[#8D8D8D,thickness=2].> Db_tickets : <color:#8D8D8D>sqlc compiled queries
Gateway .[#8D8D8D,thickness=2].> Bus : <color:#8D8D8D>[...]
Web .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>ConnectRPC / REST + Protovalidate
Docs .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>Scalar Try-It-Out REST calls
Agent .[#8D8D8D,thickness=2].> Web : <color:#8D8D8D>Triages tickets & replies
Agent .[#8D8D8D,thickness=2].> Docs : <color:#8D8D8D>Reads API & schema specs
@enduml
`;default:throw Error(`Unknown viewId: `+e)}};export{e as pumlSource};
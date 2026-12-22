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
skinparam rectangle<<GatewayOrder_v1_orderservice>>{
  BackgroundColor #428a4f
  FontColor #f8fafc
  BorderColor #2d5d39
}
skinparam rectangle<<GatewayUser_v1_userservice>>{
  BackgroundColor #428a4f
  FontColor #f8fafc
  BorderColor #2d5d39
}
skinparam database<<Db_order_items>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam database<<Db_orders>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam queue<<Bus>>{
  BackgroundColor #64748b
  FontColor #f8fafc
  BorderColor #475569
}
skinparam database<<Db_users>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
rectangle "==Commerce Console (React + Vite)\\n<size:10>[React 19, TypeScript, Connect-Query]</size>\\n\\nType-safe frontend built on @sf/runtime and generated @commerce/sdk" <<Web>> as Web
rectangle "Connect + Vanguard Gateway" <<Gateway>> as Gateway {
  skinparam RectangleBorderColor<<Gateway>> #428a4f
  skinparam RectangleFontColor<<Gateway>> #428a4f
  skinparam RectangleBorderStyle<<Gateway>> dashed

  rectangle "==OrderService\\n<size:10>[Go Usecase | domain: commerce | unit: monolith]</size>\\n\\n核心订单创建、查询与取消生命周期服务" <<GatewayOrder_v1_orderservice>> as GatewayOrder_v1_orderservice
  rectangle "==UserService\\n<size:10>[Go Usecase | domain: identity | unit: monolith]</size>\\n\\n核心用户档案与身份查询服务" <<GatewayUser_v1_userservice>> as GatewayUser_v1_userservice
}
database "==db:order_items\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable order_items managed by Atlas migrations and sqlc" <<Db_order_items>> as Db_order_items
database "==db:orders\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable orders managed by Atlas migrations and sqlc" <<Db_orders>> as Db_orders
queue "==Domain Event Bus\\n<size:10>[runtime/go/events]</size>\\n\\nIn-process bus locally; swappable to NATS/Kafka in runtime/go/events" <<Bus>> as Bus
database "==db:users\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable users managed by Atlas migrations and sqlc" <<Db_users>> as Db_users

GatewayOrder_v1_orderservice .[#8D8D8D,thickness=2].> GatewayUser_v1_userservice : <color:#8D8D8D>InternalClient (in-proc / RPC)
GatewayOrder_v1_orderservice .[#8D8D8D,thickness=2].> Bus : <color:#8D8D8D>[...]
GatewayUser_v1_userservice .[#8D8D8D,thickness=2].> Bus : <color:#8D8D8D>emits UserCreatedEvent
GatewayOrder_v1_orderservice .[#8D8D8D,thickness=2].> Db_order_items : <color:#8D8D8D>sqlc compiled queries
GatewayOrder_v1_orderservice .[#8D8D8D,thickness=2].> Db_orders : <color:#8D8D8D>sqlc compiled queries
GatewayUser_v1_userservice .[#8D8D8D,thickness=2].> Db_users : <color:#8D8D8D>sqlc compiled queries
Web .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>ConnectRPC / REST + Protovalidate
@enduml
`;case`index`:return`@startuml
title "Commerce System Context"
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

skinparam person<<User>>{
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
skinparam database<<Db_order_items>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam database<<Db_orders>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam database<<Db_users>>{
  BackgroundColor #A35829
  FontColor #FFE0C2
  BorderColor #7E451D
}
skinparam queue<<Bus>>{
  BackgroundColor #64748b
  FontColor #f8fafc
  BorderColor #475569
}
person "==Operator\\n\\nManages users and orders via the Commerce web console" <<User>> as User
rectangle "==Commerce Console (React + Vite)\\n<size:10>[React 19, TypeScript, Connect-Query]</size>\\n\\nType-safe frontend built on @sf/runtime and generated @commerce/sdk" <<Web>> as Web
rectangle "==Commerce Docs (Astro Starlight)\\n<size:10>[Astro Starlight, Scalar, LikeC4]</size>\\n\\nScalar OpenAPI 3.1, LikeC4 views, tbls ERD, specs, and AI Context" <<Docs>> as Docs
rectangle "==Connect + Vanguard Gateway\\n<size:10>[Go, connect-go v2, vanguard]</size>\\n\\nExposes ConnectRPC v2, gRPC, gRPC-Web, and REST/JSON on :8080" <<Gateway>> as Gateway
database "==db:order_items\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable order_items managed by Atlas migrations and sqlc" <<Db_order_items>> as Db_order_items
database "==db:orders\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable orders managed by Atlas migrations and sqlc" <<Db_orders>> as Db_orders
database "==db:users\\n<size:10>[SQLite (local) / PostgreSQL (prod)]</size>\\n\\nTable users managed by Atlas migrations and sqlc" <<Db_users>> as Db_users
queue "==Domain Event Bus\\n<size:10>[runtime/go/events]</size>\\n\\nIn-process bus locally; swappable to NATS/Kafka in runtime/go/events" <<Bus>> as Bus

Gateway .[#8D8D8D,thickness=2].> Db_order_items : <color:#8D8D8D>sqlc compiled queries
Gateway .[#8D8D8D,thickness=2].> Db_orders : <color:#8D8D8D>sqlc compiled queries
Gateway .[#8D8D8D,thickness=2].> Db_users : <color:#8D8D8D>sqlc compiled queries
Gateway .[#8D8D8D,thickness=2].> Bus : <color:#8D8D8D>[...]
Web .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>ConnectRPC / REST + Protovalidate
Docs .[#8D8D8D,thickness=2].> Gateway : <color:#8D8D8D>Scalar Try-It-Out REST calls
User .[#8D8D8D,thickness=2].> Web : <color:#8D8D8D>Manages users & orders
User .[#8D8D8D,thickness=2].> Docs : <color:#8D8D8D>Explores API & architecture docs
@enduml
`;default:throw Error(`Unknown viewId: `+e)}};export{e as pumlSource};
var e=e=>{switch(e){case`generated_topology`:return`direction: down

"Web": {
  label: "Helpdesk Board (React + Vite)"
}
"Gateway": {
  label: "Connect + Vanguard Gateway"

  "Ticket_v1_ticketservice": {
    label: "TicketService"
  }
}
"Bus": {
  label: "Domain Event Bus"
  shape: queue
}
"Db_ticket_comments": {
  label: "db:ticket_comments"
  shape: stored_data
}
"Db_tickets": {
  label: "db:tickets"
  shape: stored_data
}

"Gateway"."Ticket_v1_ticketservice" -> "Bus": "[...]"
"Gateway"."Ticket_v1_ticketservice" -> "Db_ticket_comments": "sqlc compiled queries"
"Gateway"."Ticket_v1_ticketservice" -> "Db_tickets": "sqlc compiled queries"
"Web" -> "Gateway": "ConnectRPC / REST + Protovalidate"
`;case`index`:return`direction: down

"Agent": {
  label: "Support Agent"
  shape: c4-person
}
"Web": {
  label: "Helpdesk Board (React + Vite)"
}
"Docs": {
  label: "Helpdesk Docs (Astro Starlight)"
}
"Gateway": {
  label: "Connect + Vanguard Gateway"
}
"Db_ticket_comments": {
  label: "db:ticket_comments"
  shape: stored_data
}
"Db_tickets": {
  label: "db:tickets"
  shape: stored_data
}
"Bus": {
  label: "Domain Event Bus"
  shape: queue
}

"Gateway" -> "Db_ticket_comments": "sqlc compiled queries"
"Gateway" -> "Db_tickets": "sqlc compiled queries"
"Gateway" -> "Bus": "[...]"
"Web" -> "Gateway": "ConnectRPC / REST + Protovalidate"
"Docs" -> "Gateway": "Scalar Try-It-Out REST calls"
"Agent" -> "Web": "Triages tickets & replies"
"Agent" -> "Docs": "Reads API & schema specs"
`;default:throw Error(`Unknown viewId: `+e)}};export{e as d2Source};
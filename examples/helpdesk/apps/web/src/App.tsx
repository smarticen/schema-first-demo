import { useMemo, useRef, useState } from "react";
import { TransportProvider } from "@connectrpc/connect-query";
import { createApiTransport, DEMO_ROLE_PERMISSIONS, type DemoRole } from "@helpdesk/sdk";
import { TicketsBoard } from "./features/ticket/TicketsBoard";

export default function App() {
  const [role, setRole] = useState<DemoRole>("operator");
  const roleRef = useRef<DemoRole>(role);
  roleRef.current = role;

  const transport = useMemo(
    () =>
      createApiTransport({
        baseUrl: "/api-proxy",
        getRole: () => roleRef.current,
        getUserId: () => `agent-${roleRef.current}`,
      }),
    [],
  );

  const perms = DEMO_ROLE_PERMISSIONS[role];

  return (
    <TransportProvider transport={transport}>
      <div className="shell">
        <header className="topbar">
          <div>
            <h1 className="title">Example #2: Helpdesk Ticket Board</h1>
            <p className="subtitle">Independent domain built on the exact same Schema-First Platform (zero platform edits)</p>
          </div>
          <div style={{ display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap" }}>
            <select value={role} onChange={(e) => setRole(e.target.value as DemoRole)}>
              <option value="admin">admin</option>
              <option value="operator">operator</option>
              <option value="viewer">viewer</option>
              <option value="guest">guest (anonymous)</option>
            </select>
            {perms.length === 0 ? (
              <span className="badge err">Anonymous</span>
            ) : (
              perms.map((p) => (
                <span key={p} className="badge ok">
                  {p}
                </span>
              ))
            )}
          </div>
        </header>
        <div className="links" style={{ display: "flex", gap: 16, marginBottom: 16 }}>
          <a href="http://localhost:4322/" target="_blank" rel="noreferrer">Starlight Docs</a>
          <a href="http://localhost:4322/api-reference/" target="_blank" rel="noreferrer">Scalar OpenAPI 3.1</a>
          <a href="http://localhost:4322/architecture/" target="_blank" rel="noreferrer">LikeC4 Architecture</a>
        </div>
        <TicketsBoard role={role} />
      </div>
    </TransportProvider>
  );
}

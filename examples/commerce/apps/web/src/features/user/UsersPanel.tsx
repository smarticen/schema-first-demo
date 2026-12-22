import { useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  CreateUserRequestSchema,
  createUser,
  DEMO_ROLE_PERMISSIONS,
  listUsers,
  parseSchemaError,
  Permissions,
  roleHasPermission,
  validateProtoMessage,
  type DemoRole,
} from "@commerce/sdk";

export function UsersPanel({ role }: { role: DemoRole }) {
  const [displayName, setDisplayName] = useState("Alice Chen");
  const [email, setEmail] = useState("alice@example.com");
  const [phone, setPhone] = useState("13800138000");
  const [userRole, setUserRole] = useState("operator");
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.UserWrite);
  const usersQuery = useQuery(listUsers, { page: { pageSize: 20, pageToken: "" } });
  const createMut = useMutation(createUser, {
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Created user ${res.user?.displayName}` });
      void usersQuery.refetch();
    },
    onError: (err) => {
      const parsed = parseSchemaError(err);
      setFeedback({ ok: false, msg: parsed.info ? `[${parsed.info.code}] ${parsed.message}` : parsed.message });
    },
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
    const check = validateProtoMessage(CreateUserRequestSchema, { displayName, email, phone, role: userRole });
    if (!check.valid) {
      setFeedback({ ok: false, msg: check.issues.map((i) => `${i.field}: ${i.message}`).join("; ") });
      return;
    }
    createMut.mutate({ displayName, email, phone, role: userRole });
  }

  return (
    <section className="card">
      <h2><span>Users</span><span className="badge">{usersQuery.data?.pageInfo?.totalCount ?? 0}</span></h2>
      <form className="form-grid" onSubmit={handleSubmit}>
        <label>Display Name<input value={displayName} onChange={(e) => setDisplayName(e.target.value)} /></label>
        <label>Email (PII)<input value={email} onChange={(e) => setEmail(e.target.value)} /></label>
        <label>Phone (PII)<input value={phone} onChange={(e) => setPhone(e.target.value)} /></label>
        <label>Role<select value={userRole} onChange={(e) => setUserRole(e.target.value)}>
          <option value="viewer">viewer</option><option value="operator">operator</option><option value="admin">admin</option>
        </select></label>
        <button type="submit" disabled={createMut.isPending}>{canWrite ? "Create User" : "Create User (expect 403)"}</button>
      </form>
      {feedback && <div className={`alert ${feedback.ok ? "ok" : ""}`}>{feedback.msg}</div>}
      <div className="list">
        {(usersQuery.data?.users ?? []).map((u) => (
          <div className="item" key={u.id}>
            <div className="item-head"><strong>{u.displayName}</strong><span className="badge">{u.role}</span></div>
            <div className="mono">{u.email}</div>
          </div>
        ))}
      </div>
    </section>
  );
}

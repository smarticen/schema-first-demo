import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { apiFor, DEMO_ROLE_PERMISSIONS, Permissions, roleHasPermission, type DemoRole } from "@commerce/sdk";

export function UsersPanel({ role }: { role: DemoRole }) {
  const api = apiFor(role);
  const [displayName, setDisplayName] = useState("Alice Chen");
  const [email, setEmail] = useState("alice@example.com");
  const [phone, setPhone] = useState("13800138000");
  const [userRole, setUserRole] = useState("operator");
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.UserWrite);
  const usersQuery = useQuery({ queryKey: ["listUsers", role], queryFn: api.listUsers });
  const createMut = useMutation({ mutationFn: api.createUser,
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Created user ${res.user?.displayName}` });
      void usersQuery.refetch();
    },
    onError: (err) => {
      setFeedback({ ok: false, msg: err.message });
    },
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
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

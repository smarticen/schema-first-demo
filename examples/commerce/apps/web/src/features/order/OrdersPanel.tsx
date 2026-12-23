import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { apiFor, DEMO_ROLE_PERMISSIONS, Permissions, roleHasPermission, type DemoRole } from "@commerce/sdk";

export function OrdersPanel({ role }: { role: DemoRole }) {
  const api = apiFor(role);
  const usersQuery = useQuery({ queryKey: ["listUsers", role], queryFn: api.listUsers });
  const ordersQuery = useQuery({ queryKey: ["listOrders", role], queryFn: api.listOrders });
  const [selectedUserId, setSelectedUserId] = useState("");
  const [customerEmail, setCustomerEmail] = useState("alice@example.com");
  const [currency, setCurrency] = useState("USD");
  const [qty, setQty] = useState(2);
  const [price, setPrice] = useState(2900);
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.OrderWrite);
  const effectiveUserId = selectedUserId || usersQuery.data?.users?.[0]?.id || "";

  const createMut = useMutation({ mutationFn: api.createOrder,
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Order ${res.order?.id} created` });
      void ordersQuery.refetch();
    },
    onError: (err) => {
      setFeedback({ ok: false, msg: err.message });
    },
  });

  const cancelMut = useMutation({ mutationFn: api.cancelOrder,
    onSuccess: () => void ordersQuery.refetch(),
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
    const payload = {
      userId: effectiveUserId,
      customerEmail,
      currency,
      note: "via @commerce/sdk",
      items: [{ skuId: "SKU-1", skuName: "Pro Plan", quantity: Number(qty), unitPriceCents: String(price) }],
    };
    createMut.mutate(payload);
  }

  return (
    <section className="card">
      <h2><span>Orders</span><span className="badge">{ordersQuery.data?.pageInfo?.totalCount ?? 0}</span></h2>
      <form className="form-grid" onSubmit={handleSubmit}>
        <label>User<select value={effectiveUserId} onChange={(e) => setSelectedUserId(e.target.value)}>
          <option value="">-- select user --</option>
          {(usersQuery.data?.users ?? []).map((u) => <option key={u.id} value={u.id}>{u.displayName}</option>)}
        </select></label>
        <label>Email (PII)<input value={customerEmail} onChange={(e) => setCustomerEmail(e.target.value)} /></label>
        <label>Currency (CEL: USD/CNY/EUR)<input value={currency} onChange={(e) => setCurrency(e.target.value)} /></label>
        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
          <label>Qty<input type="number" value={qty} onChange={(e) => setQty(Number(e.target.value))} /></label>
          <label>Unit cents<input type="number" value={price} onChange={(e) => setPrice(Number(e.target.value))} /></label>
        </div>
        <button type="submit" disabled={createMut.isPending}>{canWrite ? "Create Order" : "Create Order (expect 403)"}</button>
      </form>
      {feedback && <div className={`alert ${feedback.ok ? "ok" : ""}`}>{feedback.msg}</div>}
      <div className="list">
        {(ordersQuery.data?.orders ?? []).map((o) => (
          <div className="item" key={o.id}>
            <div className="item-head">
              <strong>{o.currency} {(Number(o.totalCents) / 100).toFixed(2)}</strong>
              <div style={{ display: "flex", gap: 6 }}>
                <span className="badge">{o.status}</span>
                {o.status === "ORDER_STATUS_PENDING" && (
                  <button className="danger" onClick={() => cancelMut.mutate({ orderId: o.id, reason: "Operator cancel" })}>Cancel</button>
                )}
              </div>
            </div>
            <div className="mono">{o.id}</div>
          </div>
        ))}
      </div>
    </section>
  );
}

import { useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  cancelOrder,
  createOrder,
  CreateOrderRequestSchema,
  DEMO_ROLE_PERMISSIONS,
  listOrders,
  listUsers,
  OrderStatus,
  parseSchemaError,
  Permissions,
  roleHasPermission,
  validateProtoMessage,
  type DemoRole,
} from "@commerce/sdk";

export function OrdersPanel({ role }: { role: DemoRole }) {
  const usersQuery = useQuery(listUsers, { page: { pageSize: 20, pageToken: "" } });
  const ordersQuery = useQuery(listOrders, { status: OrderStatus.UNSPECIFIED, page: { pageSize: 20, pageToken: "" } });
  const [selectedUserId, setSelectedUserId] = useState("");
  const [customerEmail, setCustomerEmail] = useState("alice@example.com");
  const [currency, setCurrency] = useState("USD");
  const [qty, setQty] = useState(2);
  const [price, setPrice] = useState(2900);
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.OrderWrite);
  const effectiveUserId = selectedUserId || usersQuery.data?.users?.[0]?.id || "";

  const createMut = useMutation(createOrder, {
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Order ${res.order?.id} created` });
      void ordersQuery.refetch();
    },
    onError: (err) => {
      const parsed = parseSchemaError(err);
      setFeedback({ ok: false, msg: parsed.info ? `[${parsed.info.code}] ${parsed.message}` : parsed.message });
    },
  });

  const cancelMut = useMutation(cancelOrder, {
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
      items: [{ skuId: "SKU-1", skuName: "Pro Plan", quantity: Number(qty), unitPriceCents: BigInt(price) }],
    };
    const check = validateProtoMessage(CreateOrderRequestSchema, payload);
    if (!check.valid) {
      setFeedback({ ok: false, msg: check.issues.map((i) => `${i.field}: ${i.message}`).join("; ") });
      return;
    }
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
                <span className="badge">{OrderStatus[o.status]}</span>
                {o.status === OrderStatus.PENDING && (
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

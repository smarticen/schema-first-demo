import { useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  addComment,
  createTicket,
  CreateTicketRequestSchema,
  DEMO_ROLE_PERMISSIONS,
  getPublicStatus,
  listTickets,
  parseSchemaError,
  Permissions,
  roleHasPermission,
  TicketStatus,
  transitionTicket,
  validateProtoMessage,
  type DemoRole,
} from "@helpdesk/sdk";

export function TicketsBoard({ role }: { role: DemoRole }) {
  const statusQuery = useQuery(getPublicStatus, {});
  const ticketsQuery = useQuery(listTickets, {
    status: TicketStatus.UNSPECIFIED,
    page: { pageSize: 20, pageToken: "" },
  });

  const [title, setTitle] = useState("SSO callback timeout");
  const [description, setDescription] = useState("Users hit 504 during OAuth redirect");
  const [reporterEmail, setReporterEmail] = useState("customer@example.com");
  const [priority, setPriority] = useState("HIGH");
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.TicketWrite);

  const createMut = useMutation(createTicket, {
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Opened ticket ${res.ticket?.id}` });
      void ticketsQuery.refetch();
      void statusQuery.refetch();
    },
    onError: (err) => {
      const parsed = parseSchemaError(err);
      setFeedback({ ok: false, msg: parsed.info ? `[${parsed.info.code}] ${parsed.message}` : parsed.message });
    },
  });

  const transitionMut = useMutation(transitionTicket, {
    onSuccess: () => {
      void ticketsQuery.refetch();
      void statusQuery.refetch();
    },
    onError: (err) => {
      const parsed = parseSchemaError(err);
      setFeedback({ ok: false, msg: parsed.info ? `[${parsed.info.code}] ${parsed.message}` : parsed.message });
    },
  });

  const commentMut = useMutation(addComment, {
    onSuccess: () => void ticketsQuery.refetch(),
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
    const payload = { title, description, reporterEmail, priority };
    const check = validateProtoMessage(CreateTicketRequestSchema, payload);
    if (!check.valid) {
      setFeedback({ ok: false, msg: check.issues.map((i) => `${i.field}: ${i.message}`).join("; ") });
      return;
    }
    createMut.mutate(payload);
  }

  return (
    <>
      <div className="banner">
        <strong>Public Status (anonymous OK):</strong>
        <span className="badge ok">{statusQuery.data?.serviceHealth ?? "..."}</span>
        <span className="badge warn">Open: {statusQuery.data?.openCount ?? 0}</span>
        <span className="badge">In Progress: {statusQuery.data?.inProgressCount ?? 0}</span>
        <span className="badge ok">Resolved: {statusQuery.data?.resolvedCount ?? 0}</span>
      </div>

      <div className="grid">
        <section className="card">
          <h2><span>New Ticket</span></h2>
          <form className="form-grid" onSubmit={handleSubmit}>
            <label>Title<input value={title} onChange={(e) => setTitle(e.target.value)} /></label>
            <label>Description<textarea rows={3} value={description} onChange={(e) => setDescription(e.target.value)} /></label>
            <label>Reporter Email (PII)<input value={reporterEmail} onChange={(e) => setReporterEmail(e.target.value)} /></label>
            <label>Priority (CEL: LOW/MEDIUM/HIGH/URGENT)<input value={priority} onChange={(e) => setPriority(e.target.value)} /></label>
            <button type="submit" disabled={createMut.isPending}>
              {canWrite ? "Open Ticket" : "Open Ticket (expect 401/403)"}
            </button>
          </form>
          {feedback && <div className={`alert ${feedback.ok ? "ok" : ""}`}>{feedback.msg}</div>}
        </section>

        <section className="card">
          <h2><span>Tickets</span><span className="badge">{ticketsQuery.data?.pageInfo?.totalCount ?? 0}</span></h2>
          {ticketsQuery.error && <div className="alert">{parseSchemaError(ticketsQuery.error).message}</div>}
          <div className="list">
            {(ticketsQuery.data?.tickets ?? []).map((t) => (
              <div className="item" key={t.id}>
                <div className="item-head">
                  <strong>{t.title}</strong>
                  <div style={{ display: "flex", gap: 6 }}>
                    <span className="badge warn">{t.priority}</span>
                    <span className="badge">{TicketStatus[t.status]}</span>
                  </div>
                </div>
                <div className="mono">{t.description}</div>
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                  {t.status === TicketStatus.OPEN && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: TicketStatus.IN_PROGRESS })}>
                      Start Work
                    </button>
                  )}
                  {(t.status === TicketStatus.OPEN || t.status === TicketStatus.IN_PROGRESS) && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: TicketStatus.RESOLVED })}>
                      Resolve
                    </button>
                  )}
                  {t.status === TicketStatus.RESOLVED && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: TicketStatus.CLOSED })}>
                      Close
                    </button>
                  )}
                  <button
                    className="secondary"
                    onClick={() => commentMut.mutate({ ticketId: t.id, author: role, body: "Status update logged" })}
                  >
                    + Quick Reply
                  </button>
                </div>
                {t.comments.length > 0 && (
                  <div className="mono">{t.comments.length} comment(s) — latest: {t.comments[t.comments.length - 1].body}</div>
                )}
              </div>
            ))}
          </div>
        </section>
      </div>
    </>
  );
}

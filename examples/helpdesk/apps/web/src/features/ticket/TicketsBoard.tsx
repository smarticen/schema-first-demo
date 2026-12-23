import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { apiFor, DEMO_ROLE_PERMISSIONS, Permissions, roleHasPermission, type DemoRole } from "@helpdesk/sdk";

export function TicketsBoard({ role }: { role: DemoRole }) {
  const api = apiFor(role);
  const statusQuery = useQuery({ queryKey: ["getPublicStatus", role], queryFn: api.getPublicStatus });
  const ticketsQuery = useQuery({ queryKey: ["listTickets", role], queryFn: api.listTickets });

  const [title, setTitle] = useState("SSO callback timeout");
  const [description, setDescription] = useState("Users hit 504 during OAuth redirect");
  const [reporterEmail, setReporterEmail] = useState("customer@example.com");
  const [priority, setPriority] = useState("HIGH");
  const [feedback, setFeedback] = useState<{ ok: boolean; msg: string } | null>(null);

  const canWrite = roleHasPermission(role, Permissions.TicketWrite);

  const createMut = useMutation({ mutationFn: api.createTicket,
    onSuccess: (res) => {
      setFeedback({ ok: true, msg: `Opened ticket ${res.ticket?.id}` });
      void ticketsQuery.refetch();
      void statusQuery.refetch();
    },
    onError: (err) => {
      setFeedback({ ok: false, msg: err.message });
    },
  });

  const transitionMut = useMutation({ mutationFn: api.transitionTicket,
    onSuccess: () => {
      void ticketsQuery.refetch();
      void statusQuery.refetch();
    },
    onError: (err) => {
      setFeedback({ ok: false, msg: err.message });
    },
  });

  const commentMut = useMutation({ mutationFn: api.addComment,
    onSuccess: () => void ticketsQuery.refetch(),
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
    const payload = { title, description, reporterEmail, priority };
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
          {ticketsQuery.error && <div className="alert">{ticketsQuery.error.message}</div>}
          <div className="list">
            {(ticketsQuery.data?.tickets ?? []).map((t) => (
              <div className="item" key={t.id}>
                <div className="item-head">
                  <strong>{t.title}</strong>
                  <div style={{ display: "flex", gap: 6 }}>
                    <span className="badge warn">{t.priority}</span>
                    <span className="badge">{t.status}</span>
                  </div>
                </div>
                <div className="mono">{t.description}</div>
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                  {t.status === "TICKET_STATUS_OPEN" && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: "TICKET_STATUS_IN_PROGRESS" })}>
                      Start Work
                    </button>
                  )}
                  {(t.status === "TICKET_STATUS_OPEN" || t.status === "TICKET_STATUS_IN_PROGRESS") && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: "TICKET_STATUS_RESOLVED" })}>
                      Resolve
                    </button>
                  )}
                  {t.status === "TICKET_STATUS_RESOLVED" && (
                    <button className="secondary" onClick={() => transitionMut.mutate({ ticketId: t.id, targetStatus: "TICKET_STATUS_CLOSED" })}>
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
                {t.comments && t.comments.length > 0 && (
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

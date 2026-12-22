package ticket

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/helpdesk/backend/internal/biz/mapper"
	gendb "example.com/helpdesk/gen/go/db"
	commonv1 "example.com/helpdesk/gen/go/proto/common/v1"
	ticketv1 "example.com/helpdesk/gen/go/proto/ticket/v1"
	sfgen "example.com/helpdesk/gen/go/sf"
	ticketv1sf "example.com/helpdesk/gen/go/sf/ticket/v1"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ ticketv1sf.TicketUsecase = (*Biz)(nil)

type Biz struct {
	queries gendb.Querier
	events  ticketv1sf.TicketServiceEventPublisher
	cache   sfgen.CacheStore
	mapper  mapper.ConverterImpl
}

func New(queries gendb.Querier, events ticketv1sf.TicketServiceEventPublisher, cacheStore sfgen.CacheStore) *Biz {
	return &Biz{queries: queries, events: events, cache: cacheStore}
}

func (b *Biz) GetPublicStatus(ctx context.Context, _ *ticketv1.GetPublicStatusRequest) (*ticketv1.GetPublicStatusResponse, error) {
	openCnt, err := b.queries.CountTicketsByStatus(ctx, "OPEN")
	if err != nil {
		return nil, err
	}
	inProgCnt, err := b.queries.CountTicketsByStatus(ctx, "IN_PROGRESS")
	if err != nil {
		return nil, err
	}
	resolvedCnt, err := b.queries.CountTicketsByStatus(ctx, "RESOLVED")
	if err != nil {
		return nil, err
	}
	return &ticketv1.GetPublicStatusResponse{
		OpenCount:       int32(openCnt),
		InProgressCount: int32(inProgCnt),
		ResolvedCount:   int32(resolvedCnt),
		ServiceHealth:   "operational",
	}, nil
}

func (b *Biz) CreateTicket(ctx context.Context, req *ticketv1.CreateTicketRequest) (*ticketv1.CreateTicketResponse, error) {
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	row, err := b.queries.InsertTicket(ctx, gendb.InsertTicketParams{
		ID:            uuid.NewString(),
		Title:         req.GetTitle(),
		Description:   req.GetDescription(),
		ReporterEmail: req.GetReporterEmail(),
		Priority:      req.GetPriority(),
		Status:        "OPEN",
		CreatedAt:     nowStr,
		UpdatedAt:     nowStr,
	})
	if err != nil {
		return nil, err
	}
	if b.cache != nil {
		b.cache.InvalidatePrefix("/ticket.v1.TicketService/GetPublicStatus")
	}
	_ = b.events.PublishTicketOpenedEvent(ctx, &ticketv1.TicketOpenedEvent{
		TicketId:   row.ID,
		Priority:   row.Priority,
		OccurredAt: timestamppb.New(now),
	})
	return &ticketv1.CreateTicketResponse{Ticket: b.mapper.ToProtoTicket(row)}, nil
}

func (b *Biz) GetTicket(ctx context.Context, req *ticketv1.GetTicketRequest) (*ticketv1.GetTicketResponse, error) {
	row, err := b.queries.GetTicketByID(ctx, req.GetTicketId())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ticketv1sf.ErrTicketErrorNotFound(req.GetTicketId())
		}
		return nil, err
	}
	comments, err := b.queries.ListCommentsByTicketID(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := b.mapper.ToProtoTicket(row)
	out.Comments = make([]*ticketv1.TicketComment, 0, len(comments))
	for _, c := range comments {
		out.Comments = append(out.Comments, b.mapper.ToProtoComment(c))
	}
	return &ticketv1.GetTicketResponse{Ticket: out}, nil
}

func (b *Biz) ListTickets(ctx context.Context, req *ticketv1.ListTicketsRequest) (*ticketv1.ListTicketsResponse, error) {
	pageSize := int64(20)
	if req.GetPage() != nil && req.GetPage().GetPageSize() > 0 {
		pageSize = int64(req.GetPage().GetPageSize())
	}
	var (
		rows  []gendb.Ticket
		total int64
		err   error
	)
	if req.GetStatus() != ticketv1.TicketStatus_TICKET_STATUS_UNSPECIFIED {
		st := statusToDB(req.GetStatus())
		rows, err = b.queries.ListTicketsByStatus(ctx, gendb.ListTicketsByStatusParams{Status: st, Limit: pageSize, Offset: 0})
		if err == nil {
			total, err = b.queries.CountTicketsByStatus(ctx, st)
		}
	} else {
		rows, err = b.queries.ListTickets(ctx, gendb.ListTicketsParams{Limit: pageSize, Offset: 0})
		if err == nil {
			total, err = b.queries.CountTickets(ctx)
		}
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	commentMap := map[string][]*ticketv1.TicketComment{}
	if len(ids) > 0 {
		allComments, err := b.queries.ListCommentsByTicketIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, c := range allComments {
			commentMap[c.TicketID] = append(commentMap[c.TicketID], b.mapper.ToProtoComment(c))
		}
	}
	out := make([]*ticketv1.Ticket, 0, len(rows))
	for _, r := range rows {
		pt := b.mapper.ToProtoTicket(r)
		pt.Comments = commentMap[r.ID]
		out = append(out, pt)
	}
	return &ticketv1.ListTicketsResponse{
		Tickets:  out,
		PageInfo: &commonv1.PageInfo{TotalCount: int32(total)},
	}, nil
}

func (b *Biz) TransitionTicket(ctx context.Context, req *ticketv1.TransitionTicketRequest) (*ticketv1.TransitionTicketResponse, error) {
	existing, err := b.queries.GetTicketByID(ctx, req.GetTicketId())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ticketv1sf.ErrTicketErrorNotFound(req.GetTicketId())
		}
		return nil, err
	}
	target := statusToDB(req.GetTargetStatus())
	if !allowedTransition(existing.Status, target) {
		return nil, ticketv1sf.ErrTicketErrorInvalidTransition(existing.Status + " -> " + target)
	}
	now := time.Now().UTC()
	updated, err := b.queries.UpdateTicketStatus(ctx, gendb.UpdateTicketStatusParams{
		Status: target, UpdatedAt: now.Format(time.RFC3339Nano), ID: req.GetTicketId(),
	})
	if err != nil {
		return nil, err
	}
	if b.cache != nil {
		b.cache.InvalidatePrefix("/ticket.v1.TicketService/GetTicket")
		b.cache.InvalidatePrefix("/ticket.v1.TicketService/GetPublicStatus")
	}
	if target == "RESOLVED" {
		_ = b.events.PublishTicketResolvedEvent(ctx, &ticketv1.TicketResolvedEvent{
			TicketId: updated.ID, OccurredAt: timestamppb.New(now),
		})
	}
	comments, _ := b.queries.ListCommentsByTicketID(ctx, updated.ID)
	out := b.mapper.ToProtoTicket(updated)
	for _, c := range comments {
		out.Comments = append(out.Comments, b.mapper.ToProtoComment(c))
	}
	return &ticketv1.TransitionTicketResponse{Ticket: out}, nil
}

func (b *Biz) AddComment(ctx context.Context, req *ticketv1.AddCommentRequest) (*ticketv1.AddCommentResponse, error) {
	if _, err := b.queries.GetTicketByID(ctx, req.GetTicketId()); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ticketv1sf.ErrTicketErrorNotFound(req.GetTicketId())
		}
		return nil, err
	}
	row, err := b.queries.InsertComment(ctx, gendb.InsertCommentParams{
		ID:        uuid.NewString(),
		TicketID:  req.GetTicketId(),
		Author:    req.GetAuthor(),
		Body:      req.GetBody(),
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return nil, err
	}
	if b.cache != nil {
		b.cache.InvalidatePrefix("/ticket.v1.TicketService/GetTicket")
	}
	return &ticketv1.AddCommentResponse{Comment: b.mapper.ToProtoComment(row)}, nil
}

func allowedTransition(from, to string) bool {
	switch from {
	case "OPEN":
		return to == "IN_PROGRESS" || to == "RESOLVED"
	case "IN_PROGRESS":
		return to == "RESOLVED"
	case "RESOLVED":
		return to == "CLOSED"
	default:
		return false
	}
}

func statusToDB(s ticketv1.TicketStatus) string {
	switch s {
	case ticketv1.TicketStatus_TICKET_STATUS_OPEN:
		return "OPEN"
	case ticketv1.TicketStatus_TICKET_STATUS_IN_PROGRESS:
		return "IN_PROGRESS"
	case ticketv1.TicketStatus_TICKET_STATUS_RESOLVED:
		return "RESOLVED"
	case ticketv1.TicketStatus_TICKET_STATUS_CLOSED:
		return "CLOSED"
	default:
		return ""
	}
}

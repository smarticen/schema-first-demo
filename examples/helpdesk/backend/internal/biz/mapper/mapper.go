package mapper

import (
	"time"

	gendb "example.com/helpdesk/gen/go/db"
	ticketv1 "example.com/helpdesk/gen/go/proto/ticket/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// goverter:converter
// goverter:output:file ./generated.go
// goverter:output:package example.com/helpdesk/backend/internal/biz/mapper
// goverter:extend ParseTimestamp
// goverter:extend ParseTicketStatus
// goverter:useZeroValueOnPointerInconsistency
// goverter:ignoreUnexported
// goverter:matchIgnoreCase
type Converter interface {
	// goverter:ignore state unknownFields sizeCache
	ToProtoComment(src gendb.TicketComment) *ticketv1.TicketComment

	// goverter:ignore state unknownFields sizeCache
	// goverter:ignore Comments
	ToProtoTicket(src gendb.Ticket) *ticketv1.Ticket
}

func ParseTimestamp(rfc3339 string) *timestamppb.Timestamp {
	if rfc3339 == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return nil
	}
	return timestamppb.New(t)
}

func ParseTicketStatus(raw string) ticketv1.TicketStatus {
	switch raw {
	case "OPEN":
		return ticketv1.TicketStatus_TICKET_STATUS_OPEN
	case "IN_PROGRESS":
		return ticketv1.TicketStatus_TICKET_STATUS_IN_PROGRESS
	case "RESOLVED":
		return ticketv1.TicketStatus_TICKET_STATUS_RESOLVED
	case "CLOSED":
		return ticketv1.TicketStatus_TICKET_STATUS_CLOSED
	default:
		return ticketv1.TicketStatus_TICKET_STATUS_UNSPECIFIED
	}
}

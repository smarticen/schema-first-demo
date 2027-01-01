package domain

// AuditCommand is used only inside the Wiki process.
type AuditCommand struct {
	SpaceID, Actor, Action, TargetID string
}

package domain

// MemberScope binds one authenticated member and space to a repository.
// Version is the caller's precondition for update and delete, zero on reads
// and creation. The owner is never taken from an editable resource.
type MemberScope struct {
	SpaceID, OwnerEmail string
	Version             int64
}

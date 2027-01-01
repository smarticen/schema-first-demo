package domain

import "testing"

func TestAuditActor(t *testing.T) {
	checkWriterActor(t, RegisterAuditWriter)
}

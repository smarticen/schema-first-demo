package domain

import (
	"fmt"

	"github.com/qmuntal/stateless"
)

const (
	AuditInitialState            = "empty"
	AuditStateEmpty              = "empty"
	AuditStateNonempty           = "nonempty"
	AuditEventRecordAuditPublish = "RecordAudit.publish"
)

var behaviorAudit = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("empty").Permit("RecordAudit.publish", "nonempty")
	sm.Configure("nonempty").PermitReentry("RecordAudit.publish")
	return sm
}()

// AuditStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func AuditStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case AuditStateEmpty, AuditStateNonempty:
		return behaviorStep(behaviorAudit, from, event, target)
	default:
		return from, fmt.Errorf("unknown Audit state %q", from)
	}
}

const (
	CompilerInitialState              = "pending"
	CompilerStatePending              = "pending"
	CompilerStatePublished            = "published"
	CompilerStateRolledBack           = "rolledBack"
	CompilerEventCompileSpaceCommit   = "CompileSpace.commit"
	CompilerEventCompileSpaceRollback = "CompileSpace.rollback"
)

var behaviorCompiler = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("pending").Permit("CompileSpace.commit", "published")
	sm.Configure("pending").Permit("CompileSpace.rollback", "rolledBack")
	return sm
}()

// CompilerStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func CompilerStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case CompilerStatePending, CompilerStatePublished, CompilerStateRolledBack:
		return behaviorStep(behaviorCompiler, from, event, target)
	default:
		return from, fmt.Errorf("unknown Compiler state %q", from)
	}
}

const (
	SpaceInitialState     = "absent"
	SpaceStateAbsent      = "absent"
	SpaceStateActive      = "active"
	SpaceStateDeleted     = "deleted"
	SpaceEventCreateSpace = "CreateSpace"
	SpaceEventUpdateSpace = "UpdateSpace"
	SpaceEventDeleteSpace = "DeleteSpace"
)

var behaviorSpace = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("absent").Permit("CreateSpace", "active")
	sm.Configure("active").PermitReentry("UpdateSpace")
	sm.Configure("active").Permit("DeleteSpace", "deleted")
	return sm
}()

// SpaceStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func SpaceStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case SpaceStateAbsent, SpaceStateActive, SpaceStateDeleted:
		return behaviorStep(behaviorSpace, from, event, target)
	default:
		return from, fmt.Errorf("unknown Space state %q", from)
	}
}

const (
	MetaSchemaInitialState          = "absent"
	MetaSchemaStateAbsent           = "absent"
	MetaSchemaStateActive           = "active"
	MetaSchemaStateDeleted          = "deleted"
	MetaSchemaEventCreateMetaSchema = "CreateMetaSchema"
	MetaSchemaEventUpdateMetaSchema = "UpdateMetaSchema"
	MetaSchemaEventDeleteMetaSchema = "DeleteMetaSchema"
)

var behaviorMetaSchema = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("absent").Permit("CreateMetaSchema", "active")
	sm.Configure("active").PermitReentry("UpdateMetaSchema")
	sm.Configure("active").Permit("DeleteMetaSchema", "deleted")
	return sm
}()

// MetaSchemaStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func MetaSchemaStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case MetaSchemaStateAbsent, MetaSchemaStateActive, MetaSchemaStateDeleted:
		return behaviorStep(behaviorMetaSchema, from, event, target)
	default:
		return from, fmt.Errorf("unknown MetaSchema state %q", from)
	}
}

const (
	RefreshInitialState        = "pending"
	RefreshStatePending        = "pending"
	RefreshStateRunning        = "running"
	RefreshStateSucceeded      = "succeeded"
	RefreshStatePartial        = "partial"
	RefreshStateFailed         = "failed"
	RefreshEventTriggerRefresh = "TriggerRefresh"
	RefreshEventFinishSuccess  = "finish.success"
	RefreshEventFinishPartial  = "finish.partial"
	RefreshEventFinishFailure  = "finish.failure"
)

var behaviorRefresh = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("pending").Permit("TriggerRefresh", "running")
	sm.Configure("running").Permit("finish.success", "succeeded")
	sm.Configure("running").Permit("finish.partial", "partial")
	sm.Configure("running").Permit("finish.failure", "failed")
	return sm
}()

// RefreshStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func RefreshStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case RefreshStatePending, RefreshStateRunning, RefreshStateSucceeded, RefreshStatePartial, RefreshStateFailed:
		return behaviorStep(behaviorRefresh, from, event, target)
	default:
		return from, fmt.Errorf("unknown Refresh state %q", from)
	}
}

const (
	SourceInitialState             = "absent"
	SourceStateAbsent              = "absent"
	SourceStatePending             = "pending"
	SourceStateSynced              = "synced"
	SourceEventCreateSource        = "CreateSource"
	SourceEventSyncSourceSaved     = "SyncSource.saved"
	SourceEventSyncSourceUnchanged = "SyncSource.unchanged"
)

var behaviorSource = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("absent").Permit("CreateSource", "pending")
	sm.Configure("pending").Permit("SyncSource.saved", "synced")
	sm.Configure("synced").PermitReentry("SyncSource.saved")
	sm.Configure("synced").PermitReentry("SyncSource.unchanged")
	return sm
}()

// SourceStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func SourceStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case SourceStateAbsent, SourceStatePending, SourceStateSynced:
		return behaviorStep(behaviorSource, from, event, target)
	default:
		return from, fmt.Errorf("unknown Source state %q", from)
	}
}

const (
	WikiPageInitialState        = "absent"
	WikiPageStateAbsent         = "absent"
	WikiPageStateActive         = "active"
	WikiPageStateDeleted        = "deleted"
	WikiPageEventCreateWikiPage = "CreateWikiPage"
	WikiPageEventUpdateWikiPage = "UpdateWikiPage"
	WikiPageEventDeleteWikiPage = "DeleteWikiPage"
)

var behaviorWikiPage = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("absent").Permit("CreateWikiPage", "active")
	sm.Configure("active").PermitReentry("UpdateWikiPage")
	sm.Configure("active").Permit("DeleteWikiPage", "deleted")
	return sm
}()

// WikiPageStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func WikiPageStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case WikiPageStateAbsent, WikiPageStateActive, WikiPageStateDeleted:
		return behaviorStep(behaviorWikiPage, from, event, target)
	default:
		return from, fmt.Errorf("unknown WikiPage state %q", from)
	}
}

const (
	RetrievalInitialState              = "pending"
	RetrievalStatePending              = "pending"
	RetrievalStateHit                  = "hit"
	RetrievalStateMiss                 = "miss"
	RetrievalEventSearchKnowledgeFound = "SearchKnowledge.found"
	RetrievalEventSearchKnowledgeEmpty = "SearchKnowledge.empty"
)

var behaviorRetrieval = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("pending").Permit("SearchKnowledge.found", "hit")
	sm.Configure("pending").Permit("SearchKnowledge.empty", "miss")
	return sm
}()

// RetrievalStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func RetrievalStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case RetrievalStatePending, RetrievalStateHit, RetrievalStateMiss:
		return behaviorStep(behaviorRetrieval, from, event, target)
	default:
		return from, fmt.Errorf("unknown Retrieval state %q", from)
	}
}

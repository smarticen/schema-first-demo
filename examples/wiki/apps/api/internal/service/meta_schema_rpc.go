package service

import (
	context "context"
	v1 "example.com/wiki/api/metaschema/v1"
	meta_schema "example.com/wiki/internal/domain/contracts/meta_schema"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
)

func decodeMetaSchemaService_Timestamp(src *timestamppb.Timestamp) (*meta_schema.Timestamp, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.Timestamp)
	{
		v := src.Seconds
		dst.Seconds = v
	}
	{
		v := src.Nanos
		dst.Nanos = v
	}
	return dst, nil
}
func encodeMetaSchemaService_Timestamp(src *meta_schema.Timestamp) (*timestamppb.Timestamp, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(timestamppb.Timestamp)
	{
		v := src.Seconds
		dst.Seconds = v
	}
	{
		v := src.Nanos
		dst.Nanos = v
	}
	return dst, nil
}
func decodeMetaSchemaService_ComputeSchemaDiffRequest(src *v1.ComputeSchemaDiffRequest) (*meta_schema.ComputeSchemaDiffRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.ComputeSchemaDiffRequest)
	{
		v := src.Id
		dst.Id = v
	}
	{
		if src.ProposedProperties != nil {
			dst.ProposedProperties = make([]*meta_schema.PropertyDef, len(src.ProposedProperties))
			for k, value := range src.ProposedProperties {
				v, err := decodeMetaSchemaService_PropertyDef(value)
				if err != nil {
					return nil, err
				}
				dst.ProposedProperties[k] = v
			}
		}
	}
	{
		if src.ProposedBlocks != nil {
			dst.ProposedBlocks = make([]*meta_schema.ContentBlockDef, len(src.ProposedBlocks))
			for k, value := range src.ProposedBlocks {
				v, err := decodeMetaSchemaService_ContentBlockDef(value)
				if err != nil {
					return nil, err
				}
				dst.ProposedBlocks[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_ComputeSchemaDiffRequest(src *meta_schema.ComputeSchemaDiffRequest) (*v1.ComputeSchemaDiffRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ComputeSchemaDiffRequest)
	{
		v := src.Id
		dst.Id = v
	}
	{
		if src.ProposedProperties != nil {
			dst.ProposedProperties = make([]*v1.PropertyDef, len(src.ProposedProperties))
			for k, value := range src.ProposedProperties {
				v, err := encodeMetaSchemaService_PropertyDef(value)
				if err != nil {
					return nil, err
				}
				dst.ProposedProperties[k] = v
			}
		}
	}
	{
		if src.ProposedBlocks != nil {
			dst.ProposedBlocks = make([]*v1.ContentBlockDef, len(src.ProposedBlocks))
			for k, value := range src.ProposedBlocks {
				v, err := encodeMetaSchemaService_ContentBlockDef(value)
				if err != nil {
					return nil, err
				}
				dst.ProposedBlocks[k] = v
			}
		}
	}
	return dst, nil
}
func decodeMetaSchemaService_ComputeSchemaDiffResponse(src *v1.ComputeSchemaDiffResponse) (*meta_schema.ComputeSchemaDiffResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.ComputeSchemaDiffResponse)
	{
		v := src.Breaking
		dst.Breaking = v
	}
	{
		if src.ImpactedPageKeys != nil {
			dst.ImpactedPageKeys = make([]string, len(src.ImpactedPageKeys))
			for k, value := range src.ImpactedPageKeys {
				v := value
				dst.ImpactedPageKeys[k] = v
			}
		}
	}
	{
		if src.Warnings != nil {
			dst.Warnings = make([]string, len(src.Warnings))
			for k, value := range src.Warnings {
				v := value
				dst.Warnings[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_ComputeSchemaDiffResponse(src *meta_schema.ComputeSchemaDiffResponse) (*v1.ComputeSchemaDiffResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ComputeSchemaDiffResponse)
	{
		v := src.Breaking
		dst.Breaking = v
	}
	{
		if src.ImpactedPageKeys != nil {
			dst.ImpactedPageKeys = make([]string, len(src.ImpactedPageKeys))
			for k, value := range src.ImpactedPageKeys {
				v := value
				dst.ImpactedPageKeys[k] = v
			}
		}
	}
	{
		if src.Warnings != nil {
			dst.Warnings = make([]string, len(src.Warnings))
			for k, value := range src.Warnings {
				v := value
				dst.Warnings[k] = v
			}
		}
	}
	return dst, nil
}
func decodeMetaSchemaService_ContentBlockDef(src *v1.ContentBlockDef) (*meta_schema.ContentBlockDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.ContentBlockDef)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Instructions
		dst.Instructions = v
	}
	{
		v := src.Rule
		dst.Rule = v
	}
	{
		v := src.Required
		dst.Required = v
	}
	return dst, nil
}
func encodeMetaSchemaService_ContentBlockDef(src *meta_schema.ContentBlockDef) (*v1.ContentBlockDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ContentBlockDef)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Instructions
		dst.Instructions = v
	}
	{
		v := src.Rule
		dst.Rule = v
	}
	{
		v := src.Required
		dst.Required = v
	}
	return dst, nil
}
func decodeMetaSchemaService_Dimension(src *v1.Dimension) (*meta_schema.Dimension, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.Dimension)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Value
		dst.Value = v
	}
	return dst, nil
}
func encodeMetaSchemaService_Dimension(src *meta_schema.Dimension) (*v1.Dimension, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.Dimension)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Value
		dst.Value = v
	}
	return dst, nil
}
func decodeMetaSchemaService_GovernanceIssue(src *v1.GovernanceIssue) (*meta_schema.GovernanceIssue, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.GovernanceIssue)
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Detail
		dst.Detail = v
	}
	{
		if src.Evidence != nil {
			dst.Evidence = make([]string, len(src.Evidence))
			for k, value := range src.Evidence {
				v := value
				dst.Evidence[k] = v
			}
		}
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	return dst, nil
}
func encodeMetaSchemaService_GovernanceIssue(src *meta_schema.GovernanceIssue) (*v1.GovernanceIssue, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.GovernanceIssue)
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Detail
		dst.Detail = v
	}
	{
		if src.Evidence != nil {
			dst.Evidence = make([]string, len(src.Evidence))
			for k, value := range src.Evidence {
				v := value
				dst.Evidence[k] = v
			}
		}
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	return dst, nil
}
func decodeMetaSchemaService_InspectGovernanceRequest(src *v1.InspectGovernanceRequest) (*meta_schema.InspectGovernanceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.InspectGovernanceRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func encodeMetaSchemaService_InspectGovernanceRequest(src *meta_schema.InspectGovernanceRequest) (*v1.InspectGovernanceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.InspectGovernanceRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func decodeMetaSchemaService_InspectGovernanceResponse(src *v1.InspectGovernanceResponse) (*meta_schema.InspectGovernanceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.InspectGovernanceResponse)
	{
		if src.Published != nil {
			dst.Published = make([]*meta_schema.MetaSchema, len(src.Published))
			for k, value := range src.Published {
				v, err := decodeMetaSchemaService_MetaSchema(value)
				if err != nil {
					return nil, err
				}
				dst.Published[k] = v
			}
		}
	}
	{
		if src.Pending != nil {
			dst.Pending = make([]*meta_schema.SchemaChange, len(src.Pending))
			for k, value := range src.Pending {
				v, err := decodeMetaSchemaService_SchemaChange(value)
				if err != nil {
					return nil, err
				}
				dst.Pending[k] = v
			}
		}
	}
	{
		if src.Issues != nil {
			dst.Issues = make([]*meta_schema.GovernanceIssue, len(src.Issues))
			for k, value := range src.Issues {
				v, err := decodeMetaSchemaService_GovernanceIssue(value)
				if err != nil {
					return nil, err
				}
				dst.Issues[k] = v
			}
		}
	}
	{
		if src.RecentChanges != nil {
			dst.RecentChanges = make([]*meta_schema.PageChange, len(src.RecentChanges))
			for k, value := range src.RecentChanges {
				v, err := decodeMetaSchemaService_PageChange(value)
				if err != nil {
					return nil, err
				}
				dst.RecentChanges[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_InspectGovernanceResponse(src *meta_schema.InspectGovernanceResponse) (*v1.InspectGovernanceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.InspectGovernanceResponse)
	{
		if src.Published != nil {
			dst.Published = make([]*v1.MetaSchema, len(src.Published))
			for k, value := range src.Published {
				v, err := encodeMetaSchemaService_MetaSchema(value)
				if err != nil {
					return nil, err
				}
				dst.Published[k] = v
			}
		}
	}
	{
		if src.Pending != nil {
			dst.Pending = make([]*v1.SchemaChange, len(src.Pending))
			for k, value := range src.Pending {
				v, err := encodeMetaSchemaService_SchemaChange(value)
				if err != nil {
					return nil, err
				}
				dst.Pending[k] = v
			}
		}
	}
	{
		if src.Issues != nil {
			dst.Issues = make([]*v1.GovernanceIssue, len(src.Issues))
			for k, value := range src.Issues {
				v, err := encodeMetaSchemaService_GovernanceIssue(value)
				if err != nil {
					return nil, err
				}
				dst.Issues[k] = v
			}
		}
	}
	{
		if src.RecentChanges != nil {
			dst.RecentChanges = make([]*v1.PageChange, len(src.RecentChanges))
			for k, value := range src.RecentChanges {
				v, err := encodeMetaSchemaService_PageChange(value)
				if err != nil {
					return nil, err
				}
				dst.RecentChanges[k] = v
			}
		}
	}
	return dst, nil
}
func decodeMetaSchemaService_MetaSchema(src *v1.MetaSchema) (*meta_schema.MetaSchema, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.MetaSchema)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SchemaKey
		dst.SchemaKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.Properties != nil {
			dst.Properties = make([]*meta_schema.PropertyDef, len(src.Properties))
			for k, value := range src.Properties {
				v, err := decodeMetaSchemaService_PropertyDef(value)
				if err != nil {
					return nil, err
				}
				dst.Properties[k] = v
			}
		}
	}
	{
		if src.Blocks != nil {
			dst.Blocks = make([]*meta_schema.ContentBlockDef, len(src.Blocks))
			for k, value := range src.Blocks {
				v, err := decodeMetaSchemaService_ContentBlockDef(value)
				if err != nil {
					return nil, err
				}
				dst.Blocks[k] = v
			}
		}
	}
	{
		v := int32(src.Status)
		dst.Status = v
	}
	{
		v, err := decodeMetaSchemaService_Timestamp(src.CreatedAt)
		if err != nil {
			return nil, err
		}
		dst.CreatedAt = v
	}
	{
		v, err := decodeMetaSchemaService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.InstancePolicy
		dst.InstancePolicy = v
	}
	{
		v := src.InstanceList
		dst.InstanceList = v
	}
	{
		v := src.Hint
		dst.Hint = v
	}
	{
		v := src.Backfill
		dst.Backfill = v
	}
	{
		if src.Questions != nil {
			dst.Questions = make([]*meta_schema.QuestionDef, len(src.Questions))
			for k, value := range src.Questions {
				v, err := decodeMetaSchemaService_QuestionDef(value)
				if err != nil {
					return nil, err
				}
				dst.Questions[k] = v
			}
		}
	}
	{
		if src.OrderedSets != nil {
			dst.OrderedSets = make([]*meta_schema.OrderedSet, len(src.OrderedSets))
			for k, value := range src.OrderedSets {
				v, err := decodeMetaSchemaService_OrderedSet(value)
				if err != nil {
					return nil, err
				}
				dst.OrderedSets[k] = v
			}
		}
	}
	{
		v := src.CoverageReview
		dst.CoverageReview = v
	}
	return dst, nil
}
func encodeMetaSchemaService_MetaSchema(src *meta_schema.MetaSchema) (*v1.MetaSchema, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.MetaSchema)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SchemaKey
		dst.SchemaKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.Properties != nil {
			dst.Properties = make([]*v1.PropertyDef, len(src.Properties))
			for k, value := range src.Properties {
				v, err := encodeMetaSchemaService_PropertyDef(value)
				if err != nil {
					return nil, err
				}
				dst.Properties[k] = v
			}
		}
	}
	{
		if src.Blocks != nil {
			dst.Blocks = make([]*v1.ContentBlockDef, len(src.Blocks))
			for k, value := range src.Blocks {
				v, err := encodeMetaSchemaService_ContentBlockDef(value)
				if err != nil {
					return nil, err
				}
				dst.Blocks[k] = v
			}
		}
	}
	{
		v := v1.MetaSchemaStatus(src.Status)
		dst.Status = v
	}
	{
		v, err := encodeMetaSchemaService_Timestamp(src.CreatedAt)
		if err != nil {
			return nil, err
		}
		dst.CreatedAt = v
	}
	{
		v, err := encodeMetaSchemaService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.InstancePolicy
		dst.InstancePolicy = v
	}
	{
		v := src.InstanceList
		dst.InstanceList = v
	}
	{
		v := src.Hint
		dst.Hint = v
	}
	{
		v := src.Backfill
		dst.Backfill = v
	}
	{
		if src.Questions != nil {
			dst.Questions = make([]*v1.QuestionDef, len(src.Questions))
			for k, value := range src.Questions {
				v, err := encodeMetaSchemaService_QuestionDef(value)
				if err != nil {
					return nil, err
				}
				dst.Questions[k] = v
			}
		}
	}
	{
		if src.OrderedSets != nil {
			dst.OrderedSets = make([]*v1.OrderedSet, len(src.OrderedSets))
			for k, value := range src.OrderedSets {
				v, err := encodeMetaSchemaService_OrderedSet(value)
				if err != nil {
					return nil, err
				}
				dst.OrderedSets[k] = v
			}
		}
	}
	{
		v := src.CoverageReview
		dst.CoverageReview = v
	}
	return dst, nil
}
func decodeMetaSchemaService_OrderedBranch(src *v1.OrderedBranch) (*meta_schema.OrderedBranch, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.OrderedBranch)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		if src.Members != nil {
			dst.Members = make([]*meta_schema.OrderedMember, len(src.Members))
			for k, value := range src.Members {
				v, err := decodeMetaSchemaService_OrderedMember(value)
				if err != nil {
					return nil, err
				}
				dst.Members[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_OrderedBranch(src *meta_schema.OrderedBranch) (*v1.OrderedBranch, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.OrderedBranch)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		if src.Members != nil {
			dst.Members = make([]*v1.OrderedMember, len(src.Members))
			for k, value := range src.Members {
				v, err := encodeMetaSchemaService_OrderedMember(value)
				if err != nil {
					return nil, err
				}
				dst.Members[k] = v
			}
		}
	}
	return dst, nil
}
func decodeMetaSchemaService_OrderedMember(src *v1.OrderedMember) (*meta_schema.OrderedMember, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.OrderedMember)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	return dst, nil
}
func encodeMetaSchemaService_OrderedMember(src *meta_schema.OrderedMember) (*v1.OrderedMember, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.OrderedMember)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	return dst, nil
}
func decodeMetaSchemaService_OrderedRange(src *v1.OrderedRange) (*meta_schema.OrderedRange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.OrderedRange)
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		v, err := decodeMetaSchemaService_RangeBound(src.Lower)
		if err != nil {
			return nil, err
		}
		dst.Lower = v
	}
	{
		v, err := decodeMetaSchemaService_RangeBound(src.Upper)
		if err != nil {
			return nil, err
		}
		dst.Upper = v
	}
	return dst, nil
}
func encodeMetaSchemaService_OrderedRange(src *meta_schema.OrderedRange) (*v1.OrderedRange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.OrderedRange)
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		v, err := encodeMetaSchemaService_RangeBound(src.Lower)
		if err != nil {
			return nil, err
		}
		dst.Lower = v
	}
	{
		v, err := encodeMetaSchemaService_RangeBound(src.Upper)
		if err != nil {
			return nil, err
		}
		dst.Upper = v
	}
	return dst, nil
}
func decodeMetaSchemaService_OrderedSet(src *v1.OrderedSet) (*meta_schema.OrderedSet, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.OrderedSet)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		if src.Branches != nil {
			dst.Branches = make([]*meta_schema.OrderedBranch, len(src.Branches))
			for k, value := range src.Branches {
				v, err := decodeMetaSchemaService_OrderedBranch(value)
				if err != nil {
					return nil, err
				}
				dst.Branches[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_OrderedSet(src *meta_schema.OrderedSet) (*v1.OrderedSet, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.OrderedSet)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		if src.Branches != nil {
			dst.Branches = make([]*v1.OrderedBranch, len(src.Branches))
			for k, value := range src.Branches {
				v, err := encodeMetaSchemaService_OrderedBranch(value)
				if err != nil {
					return nil, err
				}
				dst.Branches[k] = v
			}
		}
	}
	return dst, nil
}
func decodeMetaSchemaService_PageChange(src *v1.PageChange) (*meta_schema.PageChange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.PageChange)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		v := src.Operation
		dst.Operation = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.RunId
		dst.RunId = v
	}
	return dst, nil
}
func encodeMetaSchemaService_PageChange(src *meta_schema.PageChange) (*v1.PageChange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.PageChange)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		v := src.Operation
		dst.Operation = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.RunId
		dst.RunId = v
	}
	return dst, nil
}
func decodeMetaSchemaService_Point(src *v1.Point) (*meta_schema.Point, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.Point)
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.Text
		dst.Text = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		v := src.MemberId
		dst.MemberId = v
	}
	return dst, nil
}
func encodeMetaSchemaService_Point(src *meta_schema.Point) (*v1.Point, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.Point)
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.Text
		dst.Text = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	{
		v := src.MemberId
		dst.MemberId = v
	}
	return dst, nil
}
func decodeMetaSchemaService_PreviewEvolutionRequest(src *v1.PreviewEvolutionRequest) (*meta_schema.PreviewEvolutionRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.PreviewEvolutionRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v, err := decodeMetaSchemaService_MetaSchema(src.Proposed)
		if err != nil {
			return nil, err
		}
		dst.Proposed = v
	}
	{
		v := src.Retirement
		dst.Retirement = v
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v, err := decodeMetaSchemaService_Point(src.SamplePoint)
		if err != nil {
			return nil, err
		}
		dst.SamplePoint = v
	}
	{
		if src.SampleDimensions != nil {
			dst.SampleDimensions = make([]*meta_schema.Dimension, len(src.SampleDimensions))
			for k, value := range src.SampleDimensions {
				v, err := decodeMetaSchemaService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.SampleDimensions[k] = v
			}
		}
	}
	{
		v := src.SampleQuestionId
		dst.SampleQuestionId = v
	}
	{
		v := src.SampleOwnerId
		dst.SampleOwnerId = v
	}
	return dst, nil
}
func encodeMetaSchemaService_PreviewEvolutionRequest(src *meta_schema.PreviewEvolutionRequest) (*v1.PreviewEvolutionRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.PreviewEvolutionRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v, err := encodeMetaSchemaService_MetaSchema(src.Proposed)
		if err != nil {
			return nil, err
		}
		dst.Proposed = v
	}
	{
		v := src.Retirement
		dst.Retirement = v
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v, err := encodeMetaSchemaService_Point(src.SamplePoint)
		if err != nil {
			return nil, err
		}
		dst.SamplePoint = v
	}
	{
		if src.SampleDimensions != nil {
			dst.SampleDimensions = make([]*v1.Dimension, len(src.SampleDimensions))
			for k, value := range src.SampleDimensions {
				v, err := encodeMetaSchemaService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.SampleDimensions[k] = v
			}
		}
	}
	{
		v := src.SampleQuestionId
		dst.SampleQuestionId = v
	}
	{
		v := src.SampleOwnerId
		dst.SampleOwnerId = v
	}
	return dst, nil
}
func decodeMetaSchemaService_PropertyDef(src *v1.PropertyDef) (*meta_schema.PropertyDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.PropertyDef)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.ValueType
		dst.ValueType = v
	}
	{
		v := src.Required
		dst.Required = v
	}
	{
		v := src.TargetType
		dst.TargetType = v
	}
	{
		v := src.Multiple
		dst.Multiple = v
	}
	{
		v := src.ValuePolicy
		dst.ValuePolicy = v
	}
	{
		v := src.Options
		dst.Options = v
	}
	{
		v := src.RefRelationProp
		dst.RefRelationProp = v
	}
	{
		v := src.Applicability
		dst.Applicability = v
	}
	{
		v := src.Comparison
		dst.Comparison = v
	}
	{
		v := src.OrderedSetId
		dst.OrderedSetId = v
	}
	{
		if src.Ranges != nil {
			dst.Ranges = make([]*meta_schema.OrderedRange, len(src.Ranges))
			for k, value := range src.Ranges {
				v, err := decodeMetaSchemaService_OrderedRange(value)
				if err != nil {
					return nil, err
				}
				dst.Ranges[k] = v
			}
		}
	}
	{
		v := src.OwnerRelation
		dst.OwnerRelation = v
	}
	return dst, nil
}
func encodeMetaSchemaService_PropertyDef(src *meta_schema.PropertyDef) (*v1.PropertyDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.PropertyDef)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.ValueType
		dst.ValueType = v
	}
	{
		v := src.Required
		dst.Required = v
	}
	{
		v := src.TargetType
		dst.TargetType = v
	}
	{
		v := src.Multiple
		dst.Multiple = v
	}
	{
		v := src.ValuePolicy
		dst.ValuePolicy = v
	}
	{
		v := src.Options
		dst.Options = v
	}
	{
		v := src.RefRelationProp
		dst.RefRelationProp = v
	}
	{
		v := src.Applicability
		dst.Applicability = v
	}
	{
		v := src.Comparison
		dst.Comparison = v
	}
	{
		v := src.OrderedSetId
		dst.OrderedSetId = v
	}
	{
		if src.Ranges != nil {
			dst.Ranges = make([]*v1.OrderedRange, len(src.Ranges))
			for k, value := range src.Ranges {
				v, err := encodeMetaSchemaService_OrderedRange(value)
				if err != nil {
					return nil, err
				}
				dst.Ranges[k] = v
			}
		}
	}
	{
		v := src.OwnerRelation
		dst.OwnerRelation = v
	}
	return dst, nil
}
func decodeMetaSchemaService_QuestionDef(src *v1.QuestionDef) (*meta_schema.QuestionDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.QuestionDef)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.OwnerRelation
		dst.OwnerRelation = v
	}
	{
		v := src.PrimaryKind
		dst.PrimaryKind = v
	}
	{
		v := src.PrimaryField
		dst.PrimaryField = v
	}
	{
		v := src.OrderedSetId
		dst.OrderedSetId = v
	}
	{
		if src.AxisIds != nil {
			dst.AxisIds = make([]string, len(src.AxisIds))
			for k, value := range src.AxisIds {
				v := value
				dst.AxisIds[k] = v
			}
		}
	}
	{
		v := src.Meaning
		dst.Meaning = v
	}
	return dst, nil
}
func encodeMetaSchemaService_QuestionDef(src *meta_schema.QuestionDef) (*v1.QuestionDef, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.QuestionDef)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		v := src.OwnerRelation
		dst.OwnerRelation = v
	}
	{
		v := src.PrimaryKind
		dst.PrimaryKind = v
	}
	{
		v := src.PrimaryField
		dst.PrimaryField = v
	}
	{
		v := src.OrderedSetId
		dst.OrderedSetId = v
	}
	{
		if src.AxisIds != nil {
			dst.AxisIds = make([]string, len(src.AxisIds))
			for k, value := range src.AxisIds {
				v := value
				dst.AxisIds[k] = v
			}
		}
	}
	{
		v := src.Meaning
		dst.Meaning = v
	}
	return dst, nil
}
func decodeMetaSchemaService_RangeBound(src *v1.RangeBound) (*meta_schema.RangeBound, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.RangeBound)
	{
		v := src.Mode
		dst.Mode = v
	}
	{
		v := src.MemberId
		dst.MemberId = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	return dst, nil
}
func encodeMetaSchemaService_RangeBound(src *meta_schema.RangeBound) (*v1.RangeBound, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RangeBound)
	{
		v := src.Mode
		dst.Mode = v
	}
	{
		v := src.MemberId
		dst.MemberId = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v := src.SetId
		dst.SetId = v
	}
	{
		v := src.BranchId
		dst.BranchId = v
	}
	{
		v := src.Revision
		dst.Revision = v
	}
	return dst, nil
}
func decodeMetaSchemaService_RetireSchemaRequest(src *v1.RetireSchemaRequest) (*meta_schema.RetireSchemaRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.RetireSchemaRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Strategy
		dst.Strategy = v
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v := src.MergeReview
		dst.MergeReview = v
	}
	return dst, nil
}
func encodeMetaSchemaService_RetireSchemaRequest(src *meta_schema.RetireSchemaRequest) (*v1.RetireSchemaRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RetireSchemaRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Strategy
		dst.Strategy = v
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v := src.MergeReview
		dst.MergeReview = v
	}
	return dst, nil
}
func decodeMetaSchemaService_SchemaChange(src *v1.SchemaChange) (*meta_schema.SchemaChange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(meta_schema.SchemaChange)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Strategy
		dst.Strategy = v
	}
	{
		if src.Warnings != nil {
			dst.Warnings = make([]string, len(src.Warnings))
			for k, value := range src.Warnings {
				v := value
				dst.Warnings[k] = v
			}
		}
	}
	{
		if src.BlockedBy != nil {
			dst.BlockedBy = make([]string, len(src.BlockedBy))
			for k, value := range src.BlockedBy {
				v := value
				dst.BlockedBy[k] = v
			}
		}
	}
	{
		if src.ImpactedPageKeys != nil {
			dst.ImpactedPageKeys = make([]string, len(src.ImpactedPageKeys))
			for k, value := range src.ImpactedPageKeys {
				v := value
				dst.ImpactedPageKeys[k] = v
			}
		}
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v := src.PageCount
		dst.PageCount = v
	}
	{
		v := src.TargetVersion
		dst.TargetVersion = v
	}
	{
		if src.AffectedTypes != nil {
			dst.AffectedTypes = make([]string, len(src.AffectedTypes))
			for k, value := range src.AffectedTypes {
				v := value
				dst.AffectedTypes[k] = v
			}
		}
	}
	{
		v := src.IndirectPageCount
		dst.IndirectPageCount = v
	}
	{
		v := src.CoverageToken
		dst.CoverageToken = v
	}
	{
		v := src.ReviewRequired
		dst.ReviewRequired = v
	}
	{
		if src.CoveredPoints != nil {
			dst.CoveredPoints = make([]*meta_schema.Point, len(src.CoveredPoints))
			for k, value := range src.CoveredPoints {
				v, err := decodeMetaSchemaService_Point(value)
				if err != nil {
					return nil, err
				}
				dst.CoveredPoints[k] = v
			}
		}
	}
	{
		if src.ReviewPageKeys != nil {
			dst.ReviewPageKeys = make([]string, len(src.ReviewPageKeys))
			for k, value := range src.ReviewPageKeys {
				v := value
				dst.ReviewPageKeys[k] = v
			}
		}
	}
	{
		if src.ExitingPageKeys != nil {
			dst.ExitingPageKeys = make([]string, len(src.ExitingPageKeys))
			for k, value := range src.ExitingPageKeys {
				v := value
				dst.ExitingPageKeys[k] = v
			}
		}
	}
	return dst, nil
}
func encodeMetaSchemaService_SchemaChange(src *meta_schema.SchemaChange) (*v1.SchemaChange, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SchemaChange)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Strategy
		dst.Strategy = v
	}
	{
		if src.Warnings != nil {
			dst.Warnings = make([]string, len(src.Warnings))
			for k, value := range src.Warnings {
				v := value
				dst.Warnings[k] = v
			}
		}
	}
	{
		if src.BlockedBy != nil {
			dst.BlockedBy = make([]string, len(src.BlockedBy))
			for k, value := range src.BlockedBy {
				v := value
				dst.BlockedBy[k] = v
			}
		}
	}
	{
		if src.ImpactedPageKeys != nil {
			dst.ImpactedPageKeys = make([]string, len(src.ImpactedPageKeys))
			for k, value := range src.ImpactedPageKeys {
				v := value
				dst.ImpactedPageKeys[k] = v
			}
		}
	}
	{
		v := src.TargetId
		dst.TargetId = v
	}
	{
		v := src.PageCount
		dst.PageCount = v
	}
	{
		v := src.TargetVersion
		dst.TargetVersion = v
	}
	{
		if src.AffectedTypes != nil {
			dst.AffectedTypes = make([]string, len(src.AffectedTypes))
			for k, value := range src.AffectedTypes {
				v := value
				dst.AffectedTypes[k] = v
			}
		}
	}
	{
		v := src.IndirectPageCount
		dst.IndirectPageCount = v
	}
	{
		v := src.CoverageToken
		dst.CoverageToken = v
	}
	{
		v := src.ReviewRequired
		dst.ReviewRequired = v
	}
	{
		if src.CoveredPoints != nil {
			dst.CoveredPoints = make([]*v1.Point, len(src.CoveredPoints))
			for k, value := range src.CoveredPoints {
				v, err := encodeMetaSchemaService_Point(value)
				if err != nil {
					return nil, err
				}
				dst.CoveredPoints[k] = v
			}
		}
	}
	{
		if src.ReviewPageKeys != nil {
			dst.ReviewPageKeys = make([]string, len(src.ReviewPageKeys))
			for k, value := range src.ReviewPageKeys {
				v := value
				dst.ReviewPageKeys[k] = v
			}
		}
	}
	{
		if src.ExitingPageKeys != nil {
			dst.ExitingPageKeys = make([]string, len(src.ExitingPageKeys))
			for k, value := range src.ExitingPageKeys {
				v := value
				dst.ExitingPageKeys[k] = v
			}
		}
	}
	return dst, nil
}
func (s *MetaSchemaService) InspectGovernance(ctx context.Context, req *v1.InspectGovernanceRequest) (*v1.InspectGovernanceResponse, error) {
	input, err := decodeMetaSchemaService_InspectGovernanceRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.InspectGovernance(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeMetaSchemaService_InspectGovernanceResponse(result)
}
func (s *MetaSchemaService) PreviewEvolution(ctx context.Context, req *v1.PreviewEvolutionRequest) (*v1.SchemaChange, error) {
	input, err := decodeMetaSchemaService_PreviewEvolutionRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.PreviewEvolution(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeMetaSchemaService_SchemaChange(result)
}
func (s *MetaSchemaService) RetireSchema(ctx context.Context, req *v1.RetireSchemaRequest) (*v1.SchemaChange, error) {
	input, err := decodeMetaSchemaService_RetireSchemaRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.RetireSchema(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeMetaSchemaService_SchemaChange(result)
}
func (s *MetaSchemaService) ComputeSchemaDiff(ctx context.Context, req *v1.ComputeSchemaDiffRequest) (*v1.ComputeSchemaDiffResponse, error) {
	input, err := decodeMetaSchemaService_ComputeSchemaDiffRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ComputeSchemaDiff(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeMetaSchemaService_ComputeSchemaDiffResponse(result)
}

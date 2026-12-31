package service

import (
	context "context"
	v1 "example.com/wiki/api/metaschema/v1"
	v11 "example.com/wiki/api/wiki/v1"
	wiki_page "example.com/wiki/internal/domain/contracts/wiki_page"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
)

func decodeWikiService_Timestamp(src *timestamppb.Timestamp) (*wiki_page.Timestamp, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.Timestamp)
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
func encodeWikiService_Timestamp(src *wiki_page.Timestamp) (*timestamppb.Timestamp, error) {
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
func decodeWikiService_Dimension(src *v1.Dimension) (*wiki_page.Dimension, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.Dimension)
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
func encodeWikiService_Dimension(src *wiki_page.Dimension) (*v1.Dimension, error) {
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
func decodeWikiService_FactAlternative(src *v1.FactAlternative) (*wiki_page.FactAlternative, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.FactAlternative)
	{
		v := src.Value
		dst.Value = v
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
	return dst, nil
}
func encodeWikiService_FactAlternative(src *wiki_page.FactAlternative) (*v1.FactAlternative, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.FactAlternative)
	{
		v := src.Value
		dst.Value = v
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
	return dst, nil
}
func decodeWikiService_FactDecision(src *v1.FactDecision) (*wiki_page.FactDecision, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.FactDecision)
	{
		v, err := decodeWikiService_FactSelector(src.Key)
		if err != nil {
			return nil, err
		}
		dst.Key = v
	}
	{
		v := src.Status
		dst.Status = v
	}
	{
		v := src.Value
		dst.Value = v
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
		if src.Alternatives != nil {
			dst.Alternatives = make([]*wiki_page.FactAlternative, len(src.Alternatives))
			for k, value := range src.Alternatives {
				v, err := decodeWikiService_FactAlternative(value)
				if err != nil {
					return nil, err
				}
				dst.Alternatives[k] = v
			}
		}
	}
	{
		v := src.QuestionLabel
		dst.QuestionLabel = v
	}
	{
		v := src.TopicTitle
		dst.TopicTitle = v
	}
	{
		v := src.OwnerTitle
		dst.OwnerTitle = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.MemberLabel
		dst.MemberLabel = v
	}
	{
		v := src.BranchLabel
		dst.BranchLabel = v
	}
	{
		v := src.QuestionMeaning
		dst.QuestionMeaning = v
	}
	return dst, nil
}
func encodeWikiService_FactDecision(src *wiki_page.FactDecision) (*v1.FactDecision, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.FactDecision)
	{
		v, err := encodeWikiService_FactSelector(src.Key)
		if err != nil {
			return nil, err
		}
		dst.Key = v
	}
	{
		v := src.Status
		dst.Status = v
	}
	{
		v := src.Value
		dst.Value = v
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
		if src.Alternatives != nil {
			dst.Alternatives = make([]*v1.FactAlternative, len(src.Alternatives))
			for k, value := range src.Alternatives {
				v, err := encodeWikiService_FactAlternative(value)
				if err != nil {
					return nil, err
				}
				dst.Alternatives[k] = v
			}
		}
	}
	{
		v := src.QuestionLabel
		dst.QuestionLabel = v
	}
	{
		v := src.TopicTitle
		dst.TopicTitle = v
	}
	{
		v := src.OwnerTitle
		dst.OwnerTitle = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.MemberLabel
		dst.MemberLabel = v
	}
	{
		v := src.BranchLabel
		dst.BranchLabel = v
	}
	{
		v := src.QuestionMeaning
		dst.QuestionMeaning = v
	}
	return dst, nil
}
func decodeWikiService_FactSelector(src *v1.FactSelector) (*wiki_page.FactSelector, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.FactSelector)
	{
		v := src.TopicId
		dst.TopicId = v
	}
	{
		v := src.QuestionId
		dst.QuestionId = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v, err := decodeWikiService_Point(src.Primary)
		if err != nil {
			return nil, err
		}
		dst.Primary = v
	}
	{
		if src.Axes != nil {
			dst.Axes = make([]*wiki_page.Dimension, len(src.Axes))
			for k, value := range src.Axes {
				v, err := decodeWikiService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.Axes[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_FactSelector(src *wiki_page.FactSelector) (*v1.FactSelector, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.FactSelector)
	{
		v := src.TopicId
		dst.TopicId = v
	}
	{
		v := src.QuestionId
		dst.QuestionId = v
	}
	{
		v := src.OwnerId
		dst.OwnerId = v
	}
	{
		v, err := encodeWikiService_Point(src.Primary)
		if err != nil {
			return nil, err
		}
		dst.Primary = v
	}
	{
		if src.Axes != nil {
			dst.Axes = make([]*v1.Dimension, len(src.Axes))
			for k, value := range src.Axes {
				v, err := encodeWikiService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.Axes[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_Point(src *v1.Point) (*wiki_page.Point, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.Point)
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
func encodeWikiService_Point(src *wiki_page.Point) (*v1.Point, error) {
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
func decodeWikiService_Applicability(src *v11.Applicability) (*wiki_page.Applicability, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.Applicability)
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Values != nil {
			dst.Values = make(map[string]string, len(src.Values))
			for k, value := range src.Values {
				v := value
				dst.Values[k] = v
			}
		}
	}
	{
		if src.Comparisons != nil {
			dst.Comparisons = make(map[string]string, len(src.Comparisons))
			for k, value := range src.Comparisons {
				v := value
				dst.Comparisons[k] = v
			}
		}
	}
	{
		if src.Catalogs != nil {
			dst.Catalogs = make(map[string]string, len(src.Catalogs))
			for k, value := range src.Catalogs {
				v := value
				dst.Catalogs[k] = v
			}
		}
	}
	{
		if src.Unrestricted != nil {
			dst.Unrestricted = make([]string, len(src.Unrestricted))
			for k, value := range src.Unrestricted {
				v := value
				dst.Unrestricted[k] = v
			}
		}
	}
	{
		if src.Unknown != nil {
			dst.Unknown = make([]string, len(src.Unknown))
			for k, value := range src.Unknown {
				v := value
				dst.Unknown[k] = v
			}
		}
	}
	{
		if src.ContextEvidence != nil {
			dst.ContextEvidence = make([]string, len(src.ContextEvidence))
			for k, value := range src.ContextEvidence {
				v := value
				dst.ContextEvidence[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_Applicability(src *wiki_page.Applicability) (*v11.Applicability, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.Applicability)
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Values != nil {
			dst.Values = make(map[string]string, len(src.Values))
			for k, value := range src.Values {
				v := value
				dst.Values[k] = v
			}
		}
	}
	{
		if src.Comparisons != nil {
			dst.Comparisons = make(map[string]string, len(src.Comparisons))
			for k, value := range src.Comparisons {
				v := value
				dst.Comparisons[k] = v
			}
		}
	}
	{
		if src.Catalogs != nil {
			dst.Catalogs = make(map[string]string, len(src.Catalogs))
			for k, value := range src.Catalogs {
				v := value
				dst.Catalogs[k] = v
			}
		}
	}
	{
		if src.Unrestricted != nil {
			dst.Unrestricted = make([]string, len(src.Unrestricted))
			for k, value := range src.Unrestricted {
				v := value
				dst.Unrestricted[k] = v
			}
		}
	}
	{
		if src.Unknown != nil {
			dst.Unknown = make([]string, len(src.Unknown))
			for k, value := range src.Unknown {
				v := value
				dst.Unknown[k] = v
			}
		}
	}
	{
		if src.ContextEvidence != nil {
			dst.ContextEvidence = make([]string, len(src.ContextEvidence))
			for k, value := range src.ContextEvidence {
				v := value
				dst.ContextEvidence[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_AttributeFact(src *v11.AttributeFact) (*wiki_page.AttributeFact, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.AttributeFact)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Value
		dst.Value = v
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
		v := src.Comparison
		dst.Comparison = v
	}
	return dst, nil
}
func encodeWikiService_AttributeFact(src *wiki_page.AttributeFact) (*v11.AttributeFact, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.AttributeFact)
	{
		v := src.Key
		dst.Key = v
	}
	{
		v := src.Value
		dst.Value = v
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
		v := src.Comparison
		dst.Comparison = v
	}
	return dst, nil
}
func decodeWikiService_BrowseDirectoryRequest(src *v11.BrowseDirectoryRequest) (*wiki_page.BrowseDirectoryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.BrowseDirectoryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.NodeType
		dst.NodeType = v
	}
	{
		if src.Filters != nil {
			dst.Filters = make(map[string]string, len(src.Filters))
			for k, value := range src.Filters {
				v := value
				dst.Filters[k] = v
			}
		}
	}
	{
		v := src.Cursor
		dst.Cursor = v
	}
	{
		v := src.Limit
		dst.Limit = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		v := src.LinkedTo
		dst.LinkedTo = v
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.IncludeRecent
		dst.IncludeRecent = v
	}
	{
		if src.PageKeys != nil {
			dst.PageKeys = make([]string, len(src.PageKeys))
			for k, value := range src.PageKeys {
				v := value
				dst.PageKeys[k] = v
			}
		}
	}
	{
		v := src.LinkedFrom
		dst.LinkedFrom = v
	}
	{
		v := src.GroupLinks
		dst.GroupLinks = v
	}
	return dst, nil
}
func encodeWikiService_BrowseDirectoryRequest(src *wiki_page.BrowseDirectoryRequest) (*v11.BrowseDirectoryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.BrowseDirectoryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.NodeType
		dst.NodeType = v
	}
	{
		if src.Filters != nil {
			dst.Filters = make(map[string]string, len(src.Filters))
			for k, value := range src.Filters {
				v := value
				dst.Filters[k] = v
			}
		}
	}
	{
		v := src.Cursor
		dst.Cursor = v
	}
	{
		v := src.Limit
		dst.Limit = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		v := src.LinkedTo
		dst.LinkedTo = v
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.IncludeRecent
		dst.IncludeRecent = v
	}
	{
		if src.PageKeys != nil {
			dst.PageKeys = make([]string, len(src.PageKeys))
			for k, value := range src.PageKeys {
				v := value
				dst.PageKeys[k] = v
			}
		}
	}
	{
		v := src.LinkedFrom
		dst.LinkedFrom = v
	}
	{
		v := src.GroupLinks
		dst.GroupLinks = v
	}
	return dst, nil
}
func decodeWikiService_BrowseDirectoryResponse(src *v11.BrowseDirectoryResponse) (*wiki_page.BrowseDirectoryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.BrowseDirectoryResponse)
	{
		if src.Groups != nil {
			dst.Groups = make([]*wiki_page.DirectoryGroup, len(src.Groups))
			for k, value := range src.Groups {
				v, err := decodeWikiService_DirectoryGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Groups[k] = v
			}
		}
	}
	{
		if src.Items != nil {
			dst.Items = make([]*wiki_page.PageListing, len(src.Items))
			for k, value := range src.Items {
				v, err := decodeWikiService_PageListing(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		v := src.NextCursor
		dst.NextCursor = v
	}
	{
		v := src.Total
		dst.Total = v
	}
	{
		if src.FrequentEntities != nil {
			dst.FrequentEntities = make([]*wiki_page.FrequentEntity, len(src.FrequentEntities))
			for k, value := range src.FrequentEntities {
				v, err := decodeWikiService_FrequentEntity(value)
				if err != nil {
					return nil, err
				}
				dst.FrequentEntities[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_BrowseDirectoryResponse(src *wiki_page.BrowseDirectoryResponse) (*v11.BrowseDirectoryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.BrowseDirectoryResponse)
	{
		if src.Groups != nil {
			dst.Groups = make([]*v11.DirectoryGroup, len(src.Groups))
			for k, value := range src.Groups {
				v, err := encodeWikiService_DirectoryGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Groups[k] = v
			}
		}
	}
	{
		if src.Items != nil {
			dst.Items = make([]*v11.PageListing, len(src.Items))
			for k, value := range src.Items {
				v, err := encodeWikiService_PageListing(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		v := src.NextCursor
		dst.NextCursor = v
	}
	{
		v := src.Total
		dst.Total = v
	}
	{
		if src.FrequentEntities != nil {
			dst.FrequentEntities = make([]*v11.FrequentEntity, len(src.FrequentEntities))
			for k, value := range src.FrequentEntities {
				v, err := encodeWikiService_FrequentEntity(value)
				if err != nil {
					return nil, err
				}
				dst.FrequentEntities[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_CaseReview(src *v11.CaseReview) (*wiki_page.CaseReview, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.CaseReview)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Tag
		dst.Tag = v
	}
	{
		v := src.Agent
		dst.Agent = v
	}
	{
		v := src.Folder
		dst.Folder = v
	}
	{
		v, err := decodeWikiService_WriteCaseRequest(src.Proposal)
		if err != nil {
			return nil, err
		}
		dst.Proposal = v
	}
	{
		v := src.Stale
		dst.Stale = v
	}
	{
		v := src.SubmittedAt
		dst.SubmittedAt = v
	}
	return dst, nil
}
func encodeWikiService_CaseReview(src *wiki_page.CaseReview) (*v11.CaseReview, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.CaseReview)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Tag
		dst.Tag = v
	}
	{
		v := src.Agent
		dst.Agent = v
	}
	{
		v := src.Folder
		dst.Folder = v
	}
	{
		v, err := encodeWikiService_WriteCaseRequest(src.Proposal)
		if err != nil {
			return nil, err
		}
		dst.Proposal = v
	}
	{
		v := src.Stale
		dst.Stale = v
	}
	{
		v := src.SubmittedAt
		dst.SubmittedAt = v
	}
	return dst, nil
}
func decodeWikiService_Collaborator(src *v11.Collaborator) (*wiki_page.Collaborator, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.Collaborator)
	{
		v := src.Client
		dst.Client = v
	}
	{
		v := src.Author
		dst.Author = v
	}
	{
		v := src.Focus
		dst.Focus = v
	}
	return dst, nil
}
func encodeWikiService_Collaborator(src *wiki_page.Collaborator) (*v11.Collaborator, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.Collaborator)
	{
		v := src.Client
		dst.Client = v
	}
	{
		v := src.Author
		dst.Author = v
	}
	{
		v := src.Focus
		dst.Focus = v
	}
	return dst, nil
}
func decodeWikiService_DirectoryGroup(src *v11.DirectoryGroup) (*wiki_page.DirectoryGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.DirectoryGroup)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Count
		dst.Count = v
	}
	{
		if src.Recent != nil {
			dst.Recent = make([]*wiki_page.PageListing, len(src.Recent))
			for k, value := range src.Recent {
				v, err := decodeWikiService_PageListing(value)
				if err != nil {
					return nil, err
				}
				dst.Recent[k] = v
			}
		}
	}
	{
		v := src.SchemaKey
		dst.SchemaKey = v
	}
	return dst, nil
}
func encodeWikiService_DirectoryGroup(src *wiki_page.DirectoryGroup) (*v11.DirectoryGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.DirectoryGroup)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Count
		dst.Count = v
	}
	{
		if src.Recent != nil {
			dst.Recent = make([]*v11.PageListing, len(src.Recent))
			for k, value := range src.Recent {
				v, err := encodeWikiService_PageListing(value)
				if err != nil {
					return nil, err
				}
				dst.Recent[k] = v
			}
		}
	}
	{
		v := src.SchemaKey
		dst.SchemaKey = v
	}
	return dst, nil
}
func decodeWikiService_DocumentStatusRequest(src *v11.DocumentStatusRequest) (*wiki_page.DocumentStatusRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.DocumentStatusRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func encodeWikiService_DocumentStatusRequest(src *wiki_page.DocumentStatusRequest) (*v11.DocumentStatusRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.DocumentStatusRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func decodeWikiService_DocumentStatusResponse(src *v11.DocumentStatusResponse) (*wiki_page.DocumentStatusResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.DocumentStatusResponse)
	{
		v := src.ServerPath
		dst.ServerPath = v
	}
	{
		v := src.Room
		dst.Room = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Persisted
		dst.Persisted = v
	}
	{
		v := src.Sequence
		dst.Sequence = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Dirty
		dst.Dirty = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.SupportsBlockOrder
		dst.SupportsBlockOrder = v
	}
	{
		v := src.GrantId
		dst.GrantId = v
	}
	return dst, nil
}
func encodeWikiService_DocumentStatusResponse(src *wiki_page.DocumentStatusResponse) (*v11.DocumentStatusResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.DocumentStatusResponse)
	{
		v := src.ServerPath
		dst.ServerPath = v
	}
	{
		v := src.Room
		dst.Room = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Persisted
		dst.Persisted = v
	}
	{
		v := src.Sequence
		dst.Sequence = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Dirty
		dst.Dirty = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.SupportsBlockOrder
		dst.SupportsBlockOrder = v
	}
	{
		v := src.GrantId
		dst.GrantId = v
	}
	return dst, nil
}
func decodeWikiService_EvidenceGroup(src *v11.EvidenceGroup) (*wiki_page.EvidenceGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.EvidenceGroup)
	{
		if src.Required != nil {
			dst.Required = make([]string, len(src.Required))
			for k, value := range src.Required {
				v := value
				dst.Required[k] = v
			}
		}
	}
	{
		v := src.Excerpt
		dst.Excerpt = v
	}
	return dst, nil
}
func encodeWikiService_EvidenceGroup(src *wiki_page.EvidenceGroup) (*v11.EvidenceGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.EvidenceGroup)
	{
		if src.Required != nil {
			dst.Required = make([]string, len(src.Required))
			for k, value := range src.Required {
				v := value
				dst.Required[k] = v
			}
		}
	}
	{
		v := src.Excerpt
		dst.Excerpt = v
	}
	return dst, nil
}
func decodeWikiService_FrequentEntity(src *v11.FrequentEntity) (*wiki_page.FrequentEntity, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.FrequentEntity)
	{
		v := src.TopicId
		dst.TopicId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.ReferringPages
		dst.ReferringPages = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	return dst, nil
}
func encodeWikiService_FrequentEntity(src *wiki_page.FrequentEntity) (*v11.FrequentEntity, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.FrequentEntity)
	{
		v := src.TopicId
		dst.TopicId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.ReferringPages
		dst.ReferringPages = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	return dst, nil
}
func decodeWikiService_GetPageGraphRequest(src *v11.GetPageGraphRequest) (*wiki_page.GetPageGraphRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.GetPageGraphRequest)
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func encodeWikiService_GetPageGraphRequest(src *wiki_page.GetPageGraphRequest) (*v11.GetPageGraphRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetPageGraphRequest)
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func decodeWikiService_GetPageGraphResponse(src *v11.GetPageGraphResponse) (*wiki_page.GetPageGraphResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.GetPageGraphResponse)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		if src.Edges != nil {
			dst.Edges = make([]*wiki_page.PageEdge, len(src.Edges))
			for k, value := range src.Edges {
				v, err := decodeWikiService_PageEdge(value)
				if err != nil {
					return nil, err
				}
				dst.Edges[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_GetPageGraphResponse(src *wiki_page.GetPageGraphResponse) (*v11.GetPageGraphResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetPageGraphResponse)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		if src.Edges != nil {
			dst.Edges = make([]*v11.PageEdge, len(src.Edges))
			for k, value := range src.Edges {
				v, err := encodeWikiService_PageEdge(value)
				if err != nil {
					return nil, err
				}
				dst.Edges[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_GraphNode(src *v11.GraphNode) (*wiki_page.GraphNode, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.GraphNode)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Highlighted
		dst.Highlighted = v
	}
	return dst, nil
}
func encodeWikiService_GraphNode(src *wiki_page.GraphNode) (*v11.GraphNode, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GraphNode)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Highlighted
		dst.Highlighted = v
	}
	return dst, nil
}
func decodeWikiService_KnowledgeEntry(src *v11.KnowledgeEntry) (*wiki_page.KnowledgeEntry, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.KnowledgeEntry)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.BlockKey
		dst.BlockKey = v
	}
	{
		v := src.Text
		dst.Text = v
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
		if src.MediaRefs != nil {
			dst.MediaRefs = make([]string, len(src.MediaRefs))
			for k, value := range src.MediaRefs {
				v := value
				dst.MediaRefs[k] = v
			}
		}
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]*wiki_page.Applicability, len(src.Scopes))
			for k, value := range src.Scopes {
				v, err := decodeWikiService_Applicability(value)
				if err != nil {
					return nil, err
				}
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v := src.Rule
		dst.Rule = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.StepNo
		dst.StepNo = v
	}
	{
		if src.Support != nil {
			dst.Support = make([]*wiki_page.EvidenceGroup, len(src.Support))
			for k, value := range src.Support {
				v, err := decodeWikiService_EvidenceGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Support[k] = v
			}
		}
	}
	{
		v := src.SourceIdentity
		dst.SourceIdentity = v
	}
	{
		v := src.SectionTitle
		dst.SectionTitle = v
	}
	{
		v := src.AssertionKey
		dst.AssertionKey = v
	}
	{
		v := src.ReviewNote
		dst.ReviewNote = v
	}
	{
		if src.Facts != nil {
			dst.Facts = make([]*wiki_page.FactDecision, len(src.Facts))
			for k, value := range src.Facts {
				v, err := decodeWikiService_FactDecision(value)
				if err != nil {
					return nil, err
				}
				dst.Facts[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_KnowledgeEntry(src *wiki_page.KnowledgeEntry) (*v11.KnowledgeEntry, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.KnowledgeEntry)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.BlockKey
		dst.BlockKey = v
	}
	{
		v := src.Text
		dst.Text = v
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
		if src.MediaRefs != nil {
			dst.MediaRefs = make([]string, len(src.MediaRefs))
			for k, value := range src.MediaRefs {
				v := value
				dst.MediaRefs[k] = v
			}
		}
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]*v11.Applicability, len(src.Scopes))
			for k, value := range src.Scopes {
				v, err := encodeWikiService_Applicability(value)
				if err != nil {
					return nil, err
				}
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v := src.Rule
		dst.Rule = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.StepNo
		dst.StepNo = v
	}
	{
		if src.Support != nil {
			dst.Support = make([]*v11.EvidenceGroup, len(src.Support))
			for k, value := range src.Support {
				v, err := encodeWikiService_EvidenceGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Support[k] = v
			}
		}
	}
	{
		v := src.SourceIdentity
		dst.SourceIdentity = v
	}
	{
		v := src.SectionTitle
		dst.SectionTitle = v
	}
	{
		v := src.AssertionKey
		dst.AssertionKey = v
	}
	{
		v := src.ReviewNote
		dst.ReviewNote = v
	}
	{
		if src.Facts != nil {
			dst.Facts = make([]*v1.FactDecision, len(src.Facts))
			for k, value := range src.Facts {
				v, err := encodeWikiService_FactDecision(value)
				if err != nil {
					return nil, err
				}
				dst.Facts[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_LibraryItem(src *v11.LibraryItem) (*wiki_page.LibraryItem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.LibraryItem)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Parent
		dst.Parent = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.Author
		dst.Author = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.IsMine
		dst.IsMine = v
	}
	{
		v := src.Etag
		dst.Etag = v
	}
	return dst, nil
}
func encodeWikiService_LibraryItem(src *wiki_page.LibraryItem) (*v11.LibraryItem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.LibraryItem)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Parent
		dst.Parent = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.Author
		dst.Author = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.IsMine
		dst.IsMine = v
	}
	{
		v := src.Etag
		dst.Etag = v
	}
	return dst, nil
}
func decodeWikiService_ListCaseReviewsRequest(src *v11.ListCaseReviewsRequest) (*wiki_page.ListCaseReviewsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ListCaseReviewsRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AfterId
		dst.AfterId = v
	}
	return dst, nil
}
func encodeWikiService_ListCaseReviewsRequest(src *wiki_page.ListCaseReviewsRequest) (*v11.ListCaseReviewsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ListCaseReviewsRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AfterId
		dst.AfterId = v
	}
	return dst, nil
}
func decodeWikiService_ListCaseReviewsResponse(src *v11.ListCaseReviewsResponse) (*wiki_page.ListCaseReviewsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ListCaseReviewsResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*wiki_page.CaseReview, len(src.Items))
			for k, value := range src.Items {
				v, err := decodeWikiService_CaseReview(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		v := src.NextId
		dst.NextId = v
	}
	return dst, nil
}
func encodeWikiService_ListCaseReviewsResponse(src *wiki_page.ListCaseReviewsResponse) (*v11.ListCaseReviewsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ListCaseReviewsResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*v11.CaseReview, len(src.Items))
			for k, value := range src.Items {
				v, err := encodeWikiService_CaseReview(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		v := src.NextId
		dst.NextId = v
	}
	return dst, nil
}
func decodeWikiService_ListLibraryRequest(src *v11.ListLibraryRequest) (*wiki_page.ListLibraryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ListLibraryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func encodeWikiService_ListLibraryRequest(src *wiki_page.ListLibraryRequest) (*v11.ListLibraryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ListLibraryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func decodeWikiService_ListLibraryResponse(src *v11.ListLibraryResponse) (*wiki_page.ListLibraryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ListLibraryResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*wiki_page.LibraryItem, len(src.Items))
			for k, value := range src.Items {
				v, err := decodeWikiService_LibraryItem(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_ListLibraryResponse(src *wiki_page.ListLibraryResponse) (*v11.ListLibraryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ListLibraryResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*v11.LibraryItem, len(src.Items))
			for k, value := range src.Items {
				v, err := encodeWikiService_LibraryItem(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_PageEdge(src *v11.PageEdge) (*wiki_page.PageEdge, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.PageEdge)
	{
		v := src.FromPageKey
		dst.FromPageKey = v
	}
	{
		v := src.ToPageKey
		dst.ToPageKey = v
	}
	{
		v := src.Relation
		dst.Relation = v
	}
	return dst, nil
}
func encodeWikiService_PageEdge(src *wiki_page.PageEdge) (*v11.PageEdge, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.PageEdge)
	{
		v := src.FromPageKey
		dst.FromPageKey = v
	}
	{
		v := src.ToPageKey
		dst.ToPageKey = v
	}
	{
		v := src.Relation
		dst.Relation = v
	}
	return dst, nil
}
func decodeWikiService_PageListing(src *v11.PageListing) (*wiki_page.PageListing, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.PageListing)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		if src.Attributes != nil {
			dst.Attributes = make(map[string]string, len(src.Attributes))
			for k, value := range src.Attributes {
				v := value
				dst.Attributes[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v, err := decodeWikiService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.Summary
		dst.Summary = v
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.TopicId
		dst.TopicId = v
	}
	return dst, nil
}
func encodeWikiService_PageListing(src *wiki_page.PageListing) (*v11.PageListing, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.PageListing)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		if src.Attributes != nil {
			dst.Attributes = make(map[string]string, len(src.Attributes))
			for k, value := range src.Attributes {
				v := value
				dst.Attributes[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v, err := encodeWikiService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.Summary
		dst.Summary = v
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.TopicId
		dst.TopicId = v
	}
	return dst, nil
}
func decodeWikiService_ReadPublishedPageRequest(src *v11.ReadPublishedPageRequest) (*wiki_page.ReadPublishedPageRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ReadPublishedPageRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	return dst, nil
}
func encodeWikiService_ReadPublishedPageRequest(src *wiki_page.ReadPublishedPageRequest) (*v11.ReadPublishedPageRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReadPublishedPageRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	return dst, nil
}
func decodeWikiService_ReviewCaseRequest(src *v11.ReviewCaseRequest) (*wiki_page.ReviewCaseRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ReviewCaseRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Tag
		dst.Tag = v
	}
	{
		v := src.Approve
		dst.Approve = v
	}
	return dst, nil
}
func encodeWikiService_ReviewCaseRequest(src *wiki_page.ReviewCaseRequest) (*v11.ReviewCaseRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReviewCaseRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Tag
		dst.Tag = v
	}
	{
		v := src.Approve
		dst.Approve = v
	}
	return dst, nil
}
func decodeWikiService_ReviewCaseResponse(src *v11.ReviewCaseResponse) (*wiki_page.ReviewCaseResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ReviewCaseResponse)
	return dst, nil
}
func encodeWikiService_ReviewCaseResponse(src *wiki_page.ReviewCaseResponse) (*v11.ReviewCaseResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReviewCaseResponse)
	return dst, nil
}
func decodeWikiService_ReviewEntryRequest(src *v11.ReviewEntryRequest) (*wiki_page.ReviewEntryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ReviewEntryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.PageVersion
		dst.PageVersion = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.Decision
		dst.Decision = v
	}
	return dst, nil
}
func encodeWikiService_ReviewEntryRequest(src *wiki_page.ReviewEntryRequest) (*v11.ReviewEntryRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReviewEntryRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.PageVersion
		dst.PageVersion = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.Decision
		dst.Decision = v
	}
	return dst, nil
}
func decodeWikiService_ReviewEntryResponse(src *v11.ReviewEntryResponse) (*wiki_page.ReviewEntryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.ReviewEntryResponse)
	{
		v := src.Quality
		dst.Quality = v
	}
	return dst, nil
}
func encodeWikiService_ReviewEntryResponse(src *wiki_page.ReviewEntryResponse) (*v11.ReviewEntryResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReviewEntryResponse)
	{
		v := src.Quality
		dst.Quality = v
	}
	return dst, nil
}
func decodeWikiService_SaveCompleteDocumentRequest(src *v11.SaveCompleteDocumentRequest) (*wiki_page.SaveCompleteDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SaveCompleteDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		v := src.Sequence
		dst.Sequence = v
	}
	{
		v := src.Snapshot
		dst.Snapshot = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.OrderedIds != nil {
			dst.OrderedIds = make([]string, len(src.OrderedIds))
			for k, value := range src.OrderedIds {
				v := value
				dst.OrderedIds[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_SaveCompleteDocumentRequest(src *wiki_page.SaveCompleteDocumentRequest) (*v11.SaveCompleteDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SaveCompleteDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		v := src.Sequence
		dst.Sequence = v
	}
	{
		v := src.Snapshot
		dst.Snapshot = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.OrderedIds != nil {
			dst.OrderedIds = make([]string, len(src.OrderedIds))
			for k, value := range src.OrderedIds {
				v := value
				dst.OrderedIds[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_SaveCompleteDocumentResponse(src *v11.SaveCompleteDocumentResponse) (*wiki_page.SaveCompleteDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SaveCompleteDocumentResponse)
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func encodeWikiService_SaveCompleteDocumentResponse(src *wiki_page.SaveCompleteDocumentResponse) (*v11.SaveCompleteDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SaveCompleteDocumentResponse)
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func decodeWikiService_SaveLibraryItemRequest(src *v11.SaveLibraryItemRequest) (*wiki_page.SaveLibraryItemRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SaveLibraryItemRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v, err := decodeWikiService_LibraryItem(src.Item)
		if err != nil {
			return nil, err
		}
		dst.Item = v
	}
	{
		v := src.Remove
		dst.Remove = v
	}
	{
		v := src.Initial
		dst.Initial = v
	}
	return dst, nil
}
func encodeWikiService_SaveLibraryItemRequest(src *wiki_page.SaveLibraryItemRequest) (*v11.SaveLibraryItemRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SaveLibraryItemRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v, err := encodeWikiService_LibraryItem(src.Item)
		if err != nil {
			return nil, err
		}
		dst.Item = v
	}
	{
		v := src.Remove
		dst.Remove = v
	}
	{
		v := src.Initial
		dst.Initial = v
	}
	return dst, nil
}
func decodeWikiService_SaveLibraryItemResponse(src *v11.SaveLibraryItemResponse) (*wiki_page.SaveLibraryItemResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SaveLibraryItemResponse)
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func encodeWikiService_SaveLibraryItemResponse(src *wiki_page.SaveLibraryItemResponse) (*v11.SaveLibraryItemResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SaveLibraryItemResponse)
	{
		v := src.Id
		dst.Id = v
	}
	return dst, nil
}
func decodeWikiService_SpaceGraphRequest(src *v11.SpaceGraphRequest) (*wiki_page.SpaceGraphRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SpaceGraphRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.CenterId
		dst.CenterId = v
	}
	{
		v := src.Hops
		dst.Hops = v
	}
	{
		v := src.Limit
		dst.Limit = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		if src.HiddenTypes != nil {
			dst.HiddenTypes = make([]string, len(src.HiddenTypes))
			for k, value := range src.HiddenTypes {
				v := value
				dst.HiddenTypes[k] = v
			}
		}
	}
	{
		v := src.Highlight
		dst.Highlight = v
	}
	return dst, nil
}
func encodeWikiService_SpaceGraphRequest(src *wiki_page.SpaceGraphRequest) (*v11.SpaceGraphRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SpaceGraphRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.CenterId
		dst.CenterId = v
	}
	{
		v := src.Hops
		dst.Hops = v
	}
	{
		v := src.Limit
		dst.Limit = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		if src.HiddenTypes != nil {
			dst.HiddenTypes = make([]string, len(src.HiddenTypes))
			for k, value := range src.HiddenTypes {
				v := value
				dst.HiddenTypes[k] = v
			}
		}
	}
	{
		v := src.Highlight
		dst.Highlight = v
	}
	return dst, nil
}
func decodeWikiService_SpaceGraphResponse(src *v11.SpaceGraphResponse) (*wiki_page.SpaceGraphResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SpaceGraphResponse)
	{
		if src.Edges != nil {
			dst.Edges = make([]*wiki_page.PageEdge, len(src.Edges))
			for k, value := range src.Edges {
				v, err := decodeWikiService_PageEdge(value)
				if err != nil {
					return nil, err
				}
				dst.Edges[k] = v
			}
		}
	}
	{
		if src.Nodes != nil {
			dst.Nodes = make([]*wiki_page.GraphNode, len(src.Nodes))
			for k, value := range src.Nodes {
				v, err := decodeWikiService_GraphNode(value)
				if err != nil {
					return nil, err
				}
				dst.Nodes[k] = v
			}
		}
	}
	{
		v := src.Matching
		dst.Matching = v
	}
	{
		v := src.Highlighted
		dst.Highlighted = v
	}
	return dst, nil
}
func encodeWikiService_SpaceGraphResponse(src *wiki_page.SpaceGraphResponse) (*v11.SpaceGraphResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SpaceGraphResponse)
	{
		if src.Edges != nil {
			dst.Edges = make([]*v11.PageEdge, len(src.Edges))
			for k, value := range src.Edges {
				v, err := encodeWikiService_PageEdge(value)
				if err != nil {
					return nil, err
				}
				dst.Edges[k] = v
			}
		}
	}
	{
		if src.Nodes != nil {
			dst.Nodes = make([]*v11.GraphNode, len(src.Nodes))
			for k, value := range src.Nodes {
				v, err := encodeWikiService_GraphNode(value)
				if err != nil {
					return nil, err
				}
				dst.Nodes[k] = v
			}
		}
	}
	{
		v := src.Matching
		dst.Matching = v
	}
	{
		v := src.Highlighted
		dst.Highlighted = v
	}
	return dst, nil
}
func decodeWikiService_SyncDocumentRequest(src *v11.SyncDocumentRequest) (*wiki_page.SyncDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SyncDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.After
		dst.After = v
	}
	{
		v := src.Mutation
		dst.Mutation = v
	}
	{
		v := src.Payload
		dst.Payload = v
	}
	{
		v, err := decodeWikiService_Collaborator(src.Peer)
		if err != nil {
			return nil, err
		}
		dst.Peer = v
	}
	return dst, nil
}
func encodeWikiService_SyncDocumentRequest(src *wiki_page.SyncDocumentRequest) (*v11.SyncDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SyncDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.After
		dst.After = v
	}
	{
		v := src.Mutation
		dst.Mutation = v
	}
	{
		v := src.Payload
		dst.Payload = v
	}
	{
		v, err := encodeWikiService_Collaborator(src.Peer)
		if err != nil {
			return nil, err
		}
		dst.Peer = v
	}
	return dst, nil
}
func decodeWikiService_SyncDocumentResponse(src *v11.SyncDocumentResponse) (*wiki_page.SyncDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.SyncDocumentResponse)
	{
		v := src.Cursor
		dst.Cursor = v
	}
	{
		if src.Updates != nil {
			dst.Updates = make([][]byte, len(src.Updates))
			for k, value := range src.Updates {
				v := value
				dst.Updates[k] = v
			}
		}
	}
	{
		if src.Peers != nil {
			dst.Peers = make([]*wiki_page.Collaborator, len(src.Peers))
			for k, value := range src.Peers {
				v, err := decodeWikiService_Collaborator(value)
				if err != nil {
					return nil, err
				}
				dst.Peers[k] = v
			}
		}
	}
	return dst, nil
}
func encodeWikiService_SyncDocumentResponse(src *wiki_page.SyncDocumentResponse) (*v11.SyncDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SyncDocumentResponse)
	{
		v := src.Cursor
		dst.Cursor = v
	}
	{
		if src.Updates != nil {
			dst.Updates = make([][]byte, len(src.Updates))
			for k, value := range src.Updates {
				v := value
				dst.Updates[k] = v
			}
		}
	}
	{
		if src.Peers != nil {
			dst.Peers = make([]*v11.Collaborator, len(src.Peers))
			for k, value := range src.Peers {
				v, err := encodeWikiService_Collaborator(value)
				if err != nil {
					return nil, err
				}
				dst.Peers[k] = v
			}
		}
	}
	return dst, nil
}
func decodeWikiService_UploadDocumentRequest(src *v11.UploadDocumentRequest) (*wiki_page.UploadDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.UploadDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Parent
		dst.Parent = v
	}
	{
		v := src.Filename
		dst.Filename = v
	}
	{
		v := src.Content
		dst.Content = v
	}
	{
		v := src.ReplaceId
		dst.ReplaceId = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	return dst, nil
}
func encodeWikiService_UploadDocumentRequest(src *wiki_page.UploadDocumentRequest) (*v11.UploadDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.UploadDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Parent
		dst.Parent = v
	}
	{
		v := src.Filename
		dst.Filename = v
	}
	{
		v := src.Content
		dst.Content = v
	}
	{
		v := src.ReplaceId
		dst.ReplaceId = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	return dst, nil
}
func decodeWikiService_UploadDocumentResponse(src *v11.UploadDocumentResponse) (*wiki_page.UploadDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.UploadDocumentResponse)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Parts
		dst.Parts = v
	}
	return dst, nil
}
func encodeWikiService_UploadDocumentResponse(src *wiki_page.UploadDocumentResponse) (*v11.UploadDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.UploadDocumentResponse)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Parts
		dst.Parts = v
	}
	return dst, nil
}
func decodeWikiService_WikiPage(src *v11.WikiPage) (*wiki_page.WikiPage, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.WikiPage)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Summary
		dst.Summary = v
	}
	{
		v := src.MarkdownBody
		dst.MarkdownBody = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.SourceRefs != nil {
			dst.SourceRefs = make([]string, len(src.SourceRefs))
			for k, value := range src.SourceRefs {
				v := value
				dst.SourceRefs[k] = v
			}
		}
	}
	{
		v := int32(src.Status)
		dst.Status = v
	}
	{
		v, err := decodeWikiService_Timestamp(src.CreatedAt)
		if err != nil {
			return nil, err
		}
		dst.CreatedAt = v
	}
	{
		v, err := decodeWikiService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		if src.Attributes != nil {
			dst.Attributes = make(map[string]string, len(src.Attributes))
			for k, value := range src.Attributes {
				v := value
				dst.Attributes[k] = v
			}
		}
	}
	{
		if src.Entries != nil {
			dst.Entries = make([]*wiki_page.KnowledgeEntry, len(src.Entries))
			for k, value := range src.Entries {
				v, err := decodeWikiService_KnowledgeEntry(value)
				if err != nil {
					return nil, err
				}
				dst.Entries[k] = v
			}
		}
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.IdentityKey
		dst.IdentityKey = v
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		if src.Comparisons != nil {
			dst.Comparisons = make(map[string]string, len(src.Comparisons))
			for k, value := range src.Comparisons {
				v := value
				dst.Comparisons[k] = v
			}
		}
	}
	{
		if src.AttributeFacts != nil {
			dst.AttributeFacts = make([]*wiki_page.AttributeFact, len(src.AttributeFacts))
			for k, value := range src.AttributeFacts {
				v, err := decodeWikiService_AttributeFact(value)
				if err != nil {
					return nil, err
				}
				dst.AttributeFacts[k] = v
			}
		}
	}
	{
		v := src.TopicId
		dst.TopicId = v
	}
	return dst, nil
}
func encodeWikiService_WikiPage(src *wiki_page.WikiPage) (*v11.WikiPage, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.WikiPage)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Summary
		dst.Summary = v
	}
	{
		v := src.MarkdownBody
		dst.MarkdownBody = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.SourceRefs != nil {
			dst.SourceRefs = make([]string, len(src.SourceRefs))
			for k, value := range src.SourceRefs {
				v := value
				dst.SourceRefs[k] = v
			}
		}
	}
	{
		v := v11.WikiPageStatus(src.Status)
		dst.Status = v
	}
	{
		v, err := encodeWikiService_Timestamp(src.CreatedAt)
		if err != nil {
			return nil, err
		}
		dst.CreatedAt = v
	}
	{
		v, err := encodeWikiService_Timestamp(src.UpdatedAt)
		if err != nil {
			return nil, err
		}
		dst.UpdatedAt = v
	}
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		if src.Attributes != nil {
			dst.Attributes = make(map[string]string, len(src.Attributes))
			for k, value := range src.Attributes {
				v := value
				dst.Attributes[k] = v
			}
		}
	}
	{
		if src.Entries != nil {
			dst.Entries = make([]*v11.KnowledgeEntry, len(src.Entries))
			for k, value := range src.Entries {
				v, err := encodeWikiService_KnowledgeEntry(value)
				if err != nil {
					return nil, err
				}
				dst.Entries[k] = v
			}
		}
	}
	{
		v := src.Archived
		dst.Archived = v
	}
	{
		v := src.IdentityKey
		dst.IdentityKey = v
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		if src.Comparisons != nil {
			dst.Comparisons = make(map[string]string, len(src.Comparisons))
			for k, value := range src.Comparisons {
				v := value
				dst.Comparisons[k] = v
			}
		}
	}
	{
		if src.AttributeFacts != nil {
			dst.AttributeFacts = make([]*v11.AttributeFact, len(src.AttributeFacts))
			for k, value := range src.AttributeFacts {
				v, err := encodeWikiService_AttributeFact(value)
				if err != nil {
					return nil, err
				}
				dst.AttributeFacts[k] = v
			}
		}
	}
	{
		v := src.TopicId
		dst.TopicId = v
	}
	return dst, nil
}
func decodeWikiService_WriteCaseRequest(src *v11.WriteCaseRequest) (*wiki_page.WriteCaseRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.WriteCaseRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	{
		v := src.System
		dst.System = v
	}
	{
		v := src.CaseId
		dst.CaseId = v
	}
	{
		v := src.EventId
		dst.EventId = v
	}
	{
		v := src.Action
		dst.Action = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Context
		dst.Context = v
	}
	{
		v := src.Solution
		dst.Solution = v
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
		v := src.Confirmed
		dst.Confirmed = v
	}
	return dst, nil
}
func encodeWikiService_WriteCaseRequest(src *wiki_page.WriteCaseRequest) (*v11.WriteCaseRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.WriteCaseRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	{
		v := src.System
		dst.System = v
	}
	{
		v := src.CaseId
		dst.CaseId = v
	}
	{
		v := src.EventId
		dst.EventId = v
	}
	{
		v := src.Action
		dst.Action = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Context
		dst.Context = v
	}
	{
		v := src.Solution
		dst.Solution = v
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
		v := src.Confirmed
		dst.Confirmed = v
	}
	return dst, nil
}
func decodeWikiService_WriteCaseResponse(src *v11.WriteCaseResponse) (*wiki_page.WriteCaseResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(wiki_page.WriteCaseResponse)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Replayed
		dst.Replayed = v
	}
	{
		v := src.Conflict
		dst.Conflict = v
	}
	{
		v := src.ReviewId
		dst.ReviewId = v
	}
	{
		v := src.Pending
		dst.Pending = v
	}
	{
		v := src.Declined
		dst.Declined = v
	}
	return dst, nil
}
func encodeWikiService_WriteCaseResponse(src *wiki_page.WriteCaseResponse) (*v11.WriteCaseResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.WriteCaseResponse)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Replayed
		dst.Replayed = v
	}
	{
		v := src.Conflict
		dst.Conflict = v
	}
	{
		v := src.ReviewId
		dst.ReviewId = v
	}
	{
		v := src.Pending
		dst.Pending = v
	}
	{
		v := src.Declined
		dst.Declined = v
	}
	return dst, nil
}
func (s *WikiService) ReadPublishedPage(ctx context.Context, req *v11.ReadPublishedPageRequest) (*v11.WikiPage, error) {
	input, err := decodeWikiService_ReadPublishedPageRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ReadPublishedPage(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_WikiPage(result)
}
func (s *WikiService) BrowseDirectory(ctx context.Context, req *v11.BrowseDirectoryRequest) (*v11.BrowseDirectoryResponse, error) {
	input, err := decodeWikiService_BrowseDirectoryRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.BrowseDirectory(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_BrowseDirectoryResponse(result)
}
func (s *WikiService) ListLibrary(ctx context.Context, req *v11.ListLibraryRequest) (*v11.ListLibraryResponse, error) {
	input, err := decodeWikiService_ListLibraryRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListLibrary(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_ListLibraryResponse(result)
}
func (s *WikiService) SaveLibraryItem(ctx context.Context, req *v11.SaveLibraryItemRequest) (*v11.SaveLibraryItemResponse, error) {
	input, err := decodeWikiService_SaveLibraryItemRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SaveLibraryItem(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_SaveLibraryItemResponse(result)
}
func (s *WikiService) UploadDocument(ctx context.Context, req *v11.UploadDocumentRequest) (*v11.UploadDocumentResponse, error) {
	input, err := decodeWikiService_UploadDocumentRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.UploadDocument(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_UploadDocumentResponse(result)
}
func (s *WikiService) WriteCase(ctx context.Context, req *v11.WriteCaseRequest) (*v11.WriteCaseResponse, error) {
	input, err := decodeWikiService_WriteCaseRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.WriteCase(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_WriteCaseResponse(result)
}
func (s *WikiService) ListCaseReviews(ctx context.Context, req *v11.ListCaseReviewsRequest) (*v11.ListCaseReviewsResponse, error) {
	input, err := decodeWikiService_ListCaseReviewsRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListCaseReviews(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_ListCaseReviewsResponse(result)
}
func (s *WikiService) ReviewCase(ctx context.Context, req *v11.ReviewCaseRequest) (*v11.ReviewCaseResponse, error) {
	input, err := decodeWikiService_ReviewCaseRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ReviewCase(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_ReviewCaseResponse(result)
}
func (s *WikiService) DocumentStatus(ctx context.Context, req *v11.DocumentStatusRequest) (*v11.DocumentStatusResponse, error) {
	input, err := decodeWikiService_DocumentStatusRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.DocumentStatus(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_DocumentStatusResponse(result)
}
func (s *WikiService) SaveCompleteDocument(ctx context.Context, req *v11.SaveCompleteDocumentRequest) (*v11.SaveCompleteDocumentResponse, error) {
	input, err := decodeWikiService_SaveCompleteDocumentRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SaveCompleteDocument(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_SaveCompleteDocumentResponse(result)
}
func (s *WikiService) SyncDocument(ctx context.Context, req *v11.SyncDocumentRequest) (*v11.SyncDocumentResponse, error) {
	input, err := decodeWikiService_SyncDocumentRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SyncDocument(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_SyncDocumentResponse(result)
}
func (s *WikiService) SpaceGraph(ctx context.Context, req *v11.SpaceGraphRequest) (*v11.SpaceGraphResponse, error) {
	input, err := decodeWikiService_SpaceGraphRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SpaceGraph(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_SpaceGraphResponse(result)
}
func (s *WikiService) GetPageGraph(ctx context.Context, req *v11.GetPageGraphRequest) (*v11.GetPageGraphResponse, error) {
	input, err := decodeWikiService_GetPageGraphRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.GetPageGraph(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_GetPageGraphResponse(result)
}
func (s *WikiService) ReviewEntry(ctx context.Context, req *v11.ReviewEntryRequest) (*v11.ReviewEntryResponse, error) {
	input, err := decodeWikiService_ReviewEntryRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ReviewEntry(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeWikiService_ReviewEntryResponse(result)
}

package service

import (
	context "context"
	v1 "example.com/wiki/api/metaschema/v1"
	v11 "example.com/wiki/api/retrieval/v1"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
)

func decodeRetrievalService_Dimension(src *v1.Dimension) (*retrieval.Dimension, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.Dimension)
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
func encodeRetrievalService_Dimension(src *retrieval.Dimension) (*v1.Dimension, error) {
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
func decodeRetrievalService_FactAlternative(src *v1.FactAlternative) (*retrieval.FactAlternative, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.FactAlternative)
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
func encodeRetrievalService_FactAlternative(src *retrieval.FactAlternative) (*v1.FactAlternative, error) {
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
func decodeRetrievalService_FactDecision(src *v1.FactDecision) (*retrieval.FactDecision, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.FactDecision)
	{
		v, err := decodeRetrievalService_FactSelector(src.Key)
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
			dst.Alternatives = make([]*retrieval.FactAlternative, len(src.Alternatives))
			for k, value := range src.Alternatives {
				v, err := decodeRetrievalService_FactAlternative(value)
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
func encodeRetrievalService_FactDecision(src *retrieval.FactDecision) (*v1.FactDecision, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.FactDecision)
	{
		v, err := encodeRetrievalService_FactSelector(src.Key)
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
				v, err := encodeRetrievalService_FactAlternative(value)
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
func decodeRetrievalService_FactSelector(src *v1.FactSelector) (*retrieval.FactSelector, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.FactSelector)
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
		v, err := decodeRetrievalService_Point(src.Primary)
		if err != nil {
			return nil, err
		}
		dst.Primary = v
	}
	{
		if src.Axes != nil {
			dst.Axes = make([]*retrieval.Dimension, len(src.Axes))
			for k, value := range src.Axes {
				v, err := decodeRetrievalService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.Axes[k] = v
			}
		}
	}
	return dst, nil
}
func encodeRetrievalService_FactSelector(src *retrieval.FactSelector) (*v1.FactSelector, error) {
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
		v, err := encodeRetrievalService_Point(src.Primary)
		if err != nil {
			return nil, err
		}
		dst.Primary = v
	}
	{
		if src.Axes != nil {
			dst.Axes = make([]*v1.Dimension, len(src.Axes))
			for k, value := range src.Axes {
				v, err := encodeRetrievalService_Dimension(value)
				if err != nil {
					return nil, err
				}
				dst.Axes[k] = v
			}
		}
	}
	return dst, nil
}
func decodeRetrievalService_Point(src *v1.Point) (*retrieval.Point, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.Point)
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
func encodeRetrievalService_Point(src *retrieval.Point) (*v1.Point, error) {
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
func decodeRetrievalService_FileLocation(src *v11.FileLocation) (*retrieval.FileLocation, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.FileLocation)
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	{
		v := src.Preview
		dst.Preview = v
	}
	{
		if src.MediaIds != nil {
			dst.MediaIds = make([]string, len(src.MediaIds))
			for k, value := range src.MediaIds {
				v := value
				dst.MediaIds[k] = v
			}
		}
	}
	{
		v := src.PreviewUrl
		dst.PreviewUrl = v
	}
	return dst, nil
}
func encodeRetrievalService_FileLocation(src *retrieval.FileLocation) (*v11.FileLocation, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.FileLocation)
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	{
		v := src.Preview
		dst.Preview = v
	}
	{
		if src.MediaIds != nil {
			dst.MediaIds = make([]string, len(src.MediaIds))
			for k, value := range src.MediaIds {
				v := value
				dst.MediaIds[k] = v
			}
		}
	}
	{
		v := src.PreviewUrl
		dst.PreviewUrl = v
	}
	return dst, nil
}
func decodeRetrievalService_GetRawAssetRequest(src *v11.GetRawAssetRequest) (*retrieval.GetRawAssetRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.GetRawAssetRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func encodeRetrievalService_GetRawAssetRequest(src *retrieval.GetRawAssetRequest) (*v11.GetRawAssetRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetRawAssetRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func decodeRetrievalService_GetRawAssetResponse(src *v11.GetRawAssetResponse) (*retrieval.GetRawAssetResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.GetRawAssetResponse)
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.SignedUrl
		dst.SignedUrl = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.PosterUrl
		dst.PosterUrl = v
	}
	{
		v := src.IsAnimated
		dst.IsAnimated = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Caption
		dst.Caption = v
	}
	return dst, nil
}
func encodeRetrievalService_GetRawAssetResponse(src *retrieval.GetRawAssetResponse) (*v11.GetRawAssetResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetRawAssetResponse)
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.SignedUrl
		dst.SignedUrl = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.PosterUrl
		dst.PosterUrl = v
	}
	{
		v := src.IsAnimated
		dst.IsAnimated = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Caption
		dst.Caption = v
	}
	return dst, nil
}
func decodeRetrievalService_GetRawFileRequest(src *v11.GetRawFileRequest) (*retrieval.GetRawFileRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.GetRawFileRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FileId
		dst.FileId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func encodeRetrievalService_GetRawFileRequest(src *retrieval.GetRawFileRequest) (*v11.GetRawFileRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetRawFileRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FileId
		dst.FileId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func decodeRetrievalService_GetRawFileResponse(src *v11.GetRawFileResponse) (*retrieval.GetRawFileResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.GetRawFileResponse)
	{
		v := src.FileId
		dst.FileId = v
	}
	{
		v := src.Filename
		dst.Filename = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.DownloadUrl
		dst.DownloadUrl = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		v := src.LatestVersion
		dst.LatestVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.CitedBy != nil {
			dst.CitedBy = make([]string, len(src.CitedBy))
			for k, value := range src.CitedBy {
				v := value
				dst.CitedBy[k] = v
			}
		}
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.Locations != nil {
			dst.Locations = make([]*retrieval.FileLocation, len(src.Locations))
			for k, value := range src.Locations {
				v, err := decodeRetrievalService_FileLocation(value)
				if err != nil {
					return nil, err
				}
				dst.Locations[k] = v
			}
		}
	}
	{
		v := src.Sha256
		dst.Sha256 = v
	}
	{
		v := src.Size
		dst.Size = v
	}
	return dst, nil
}
func encodeRetrievalService_GetRawFileResponse(src *retrieval.GetRawFileResponse) (*v11.GetRawFileResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.GetRawFileResponse)
	{
		v := src.FileId
		dst.FileId = v
	}
	{
		v := src.Filename
		dst.Filename = v
	}
	{
		v := src.MimeType
		dst.MimeType = v
	}
	{
		v := src.DownloadUrl
		dst.DownloadUrl = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		v := src.LatestVersion
		dst.LatestVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.CitedBy != nil {
			dst.CitedBy = make([]string, len(src.CitedBy))
			for k, value := range src.CitedBy {
				v := value
				dst.CitedBy[k] = v
			}
		}
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		if src.Locations != nil {
			dst.Locations = make([]*v11.FileLocation, len(src.Locations))
			for k, value := range src.Locations {
				v, err := encodeRetrievalService_FileLocation(value)
				if err != nil {
					return nil, err
				}
				dst.Locations[k] = v
			}
		}
	}
	{
		v := src.Sha256
		dst.Sha256 = v
	}
	{
		v := src.Size
		dst.Size = v
	}
	return dst, nil
}
func decodeRetrievalService_ReadRawSourceRequest(src *v11.ReadRawSourceRequest) (*retrieval.ReadRawSourceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.ReadRawSourceRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	return dst, nil
}
func encodeRetrievalService_ReadRawSourceRequest(src *retrieval.ReadRawSourceRequest) (*v11.ReadRawSourceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReadRawSourceRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	return dst, nil
}
func decodeRetrievalService_ReadRawSourceResponse(src *v11.ReadRawSourceResponse) (*retrieval.ReadRawSourceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.ReadRawSourceResponse)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Content
		dst.Content = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		v := src.LatestVersion
		dst.LatestVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.CitedBy != nil {
			dst.CitedBy = make([]string, len(src.CitedBy))
			for k, value := range src.CitedBy {
				v := value
				dst.CitedBy[k] = v
			}
		}
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	{
		if src.MediaIds != nil {
			dst.MediaIds = make([]string, len(src.MediaIds))
			for k, value := range src.MediaIds {
				v := value
				dst.MediaIds[k] = v
			}
		}
	}
	return dst, nil
}
func encodeRetrievalService_ReadRawSourceResponse(src *retrieval.ReadRawSourceResponse) (*v11.ReadRawSourceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ReadRawSourceResponse)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Content
		dst.Content = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		v := src.LatestVersion
		dst.LatestVersion = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		if src.CitedBy != nil {
			dst.CitedBy = make([]string, len(src.CitedBy))
			for k, value := range src.CitedBy {
				v := value
				dst.CitedBy[k] = v
			}
		}
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	{
		if src.MediaIds != nil {
			dst.MediaIds = make([]string, len(src.MediaIds))
			for k, value := range src.MediaIds {
				v := value
				dst.MediaIds[k] = v
			}
		}
	}
	return dst, nil
}
func decodeRetrievalService_ResolvedSource(src *v11.ResolvedSource) (*retrieval.ResolvedSource, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.ResolvedSource)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		if src.Anchors != nil {
			dst.Anchors = make([]string, len(src.Anchors))
			for k, value := range src.Anchors {
				v := value
				dst.Anchors[k] = v
			}
		}
	}
	{
		v := src.SourceType
		dst.SourceType = v
	}
	return dst, nil
}
func encodeRetrievalService_ResolvedSource(src *retrieval.ResolvedSource) (*v11.ResolvedSource, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ResolvedSource)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.OriginUrl
		dst.OriginUrl = v
	}
	{
		if src.Anchors != nil {
			dst.Anchors = make([]string, len(src.Anchors))
			for k, value := range src.Anchors {
				v := value
				dst.Anchors[k] = v
			}
		}
	}
	{
		v := src.SourceType
		dst.SourceType = v
	}
	return dst, nil
}
func decodeRetrievalService_SearchEvidenceGroup(src *v11.SearchEvidenceGroup) (*retrieval.SearchEvidenceGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.SearchEvidenceGroup)
	{
		if src.Required != nil {
			dst.Required = make([]string, len(src.Required))
			for k, value := range src.Required {
				v := value
				dst.Required[k] = v
			}
		}
	}
	return dst, nil
}
func encodeRetrievalService_SearchEvidenceGroup(src *retrieval.SearchEvidenceGroup) (*v11.SearchEvidenceGroup, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SearchEvidenceGroup)
	{
		if src.Required != nil {
			dst.Required = make([]string, len(src.Required))
			for k, value := range src.Required {
				v := value
				dst.Required[k] = v
			}
		}
	}
	return dst, nil
}
func decodeRetrievalService_SearchHit(src *v11.SearchHit) (*retrieval.SearchHit, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.SearchHit)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Snippet
		dst.Snippet = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Score
		dst.Score = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		if src.CitationIds != nil {
			dst.CitationIds = make([]string, len(src.CitationIds))
			for k, value := range src.CitationIds {
				v := value
				dst.CitationIds[k] = v
			}
		}
	}
	{
		if src.AssetIds != nil {
			dst.AssetIds = make([]string, len(src.AssetIds))
			for k, value := range src.AssetIds {
				v := value
				dst.AssetIds[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v := src.Fresh
		dst.Fresh = v
	}
	{
		v := src.PageId
		dst.PageId = v
	}
	{
		if src.LinkedPages != nil {
			dst.LinkedPages = make([]string, len(src.LinkedPages))
			for k, value := range src.LinkedPages {
				v := value
				dst.LinkedPages[k] = v
			}
		}
	}
	{
		v := src.StepNo
		dst.StepNo = v
	}
	{
		v := src.BlockKey
		dst.BlockKey = v
	}
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Conditions != nil {
			dst.Conditions = make(map[string]string, len(src.Conditions))
			for k, value := range src.Conditions {
				v := value
				dst.Conditions[k] = v
			}
		}
	}
	{
		v := src.Coverage
		dst.Coverage = v
	}
	{
		v := src.Authoritative
		dst.Authoritative = v
	}
	{
		if src.Support != nil {
			dst.Support = make([]*retrieval.SearchEvidenceGroup, len(src.Support))
			for k, value := range src.Support {
				v, err := decodeRetrievalService_SearchEvidenceGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Support[k] = v
			}
		}
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	return dst, nil
}
func encodeRetrievalService_SearchHit(src *retrieval.SearchHit) (*v11.SearchHit, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SearchHit)
	{
		v := src.PageKey
		dst.PageKey = v
	}
	{
		v := src.Title
		dst.Title = v
	}
	{
		v := src.Snippet
		dst.Snippet = v
	}
	{
		v := src.Anchor
		dst.Anchor = v
	}
	{
		v := src.Score
		dst.Score = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.EntryId
		dst.EntryId = v
	}
	{
		if src.CitationIds != nil {
			dst.CitationIds = make([]string, len(src.CitationIds))
			for k, value := range src.CitationIds {
				v := value
				dst.CitationIds[k] = v
			}
		}
	}
	{
		if src.AssetIds != nil {
			dst.AssetIds = make([]string, len(src.AssetIds))
			for k, value := range src.AssetIds {
				v := value
				dst.AssetIds[k] = v
			}
		}
	}
	{
		v := src.Quality
		dst.Quality = v
	}
	{
		v := src.Fresh
		dst.Fresh = v
	}
	{
		v := src.PageId
		dst.PageId = v
	}
	{
		if src.LinkedPages != nil {
			dst.LinkedPages = make([]string, len(src.LinkedPages))
			for k, value := range src.LinkedPages {
				v := value
				dst.LinkedPages[k] = v
			}
		}
	}
	{
		v := src.StepNo
		dst.StepNo = v
	}
	{
		v := src.BlockKey
		dst.BlockKey = v
	}
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Conditions != nil {
			dst.Conditions = make(map[string]string, len(src.Conditions))
			for k, value := range src.Conditions {
				v := value
				dst.Conditions[k] = v
			}
		}
	}
	{
		v := src.Coverage
		dst.Coverage = v
	}
	{
		v := src.Authoritative
		dst.Authoritative = v
	}
	{
		if src.Support != nil {
			dst.Support = make([]*v11.SearchEvidenceGroup, len(src.Support))
			for k, value := range src.Support {
				v, err := encodeRetrievalService_SearchEvidenceGroup(value)
				if err != nil {
					return nil, err
				}
				dst.Support[k] = v
			}
		}
	}
	{
		v := src.Locator
		dst.Locator = v
	}
	return dst, nil
}
func decodeRetrievalService_SearchKnowledgeRequest(src *v11.SearchKnowledgeRequest) (*retrieval.SearchKnowledgeRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.SearchKnowledgeRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		v := src.ImageAssetId
		dst.ImageAssetId = v
	}
	{
		v := src.TopK
		dst.TopK = v
	}
	{
		v := src.ImageData
		dst.ImageData = v
	}
	{
		v := src.NodeType
		dst.NodeType = v
	}
	{
		v := src.SourceType
		dst.SourceType = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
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
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Conditions != nil {
			dst.Conditions = make(map[string]string, len(src.Conditions))
			for k, value := range src.Conditions {
				v := value
				dst.Conditions[k] = v
			}
		}
	}
	{
		v, err := decodeRetrievalService_FactSelector(src.Fact)
		if err != nil {
			return nil, err
		}
		dst.Fact = v
	}
	{
		v := src.EvidenceBudget
		dst.EvidenceBudget = v
	}
	return dst, nil
}
func encodeRetrievalService_SearchKnowledgeRequest(src *retrieval.SearchKnowledgeRequest) (*v11.SearchKnowledgeRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SearchKnowledgeRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Query
		dst.Query = v
	}
	{
		v := src.ImageAssetId
		dst.ImageAssetId = v
	}
	{
		v := src.TopK
		dst.TopK = v
	}
	{
		v := src.ImageData
		dst.ImageData = v
	}
	{
		v := src.NodeType
		dst.NodeType = v
	}
	{
		v := src.SourceType
		dst.SourceType = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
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
		v := src.Subject
		dst.Subject = v
	}
	{
		if src.Conditions != nil {
			dst.Conditions = make(map[string]string, len(src.Conditions))
			for k, value := range src.Conditions {
				v := value
				dst.Conditions[k] = v
			}
		}
	}
	{
		v, err := encodeRetrievalService_FactSelector(src.Fact)
		if err != nil {
			return nil, err
		}
		dst.Fact = v
	}
	{
		v := src.EvidenceBudget
		dst.EvidenceBudget = v
	}
	return dst, nil
}
func decodeRetrievalService_SearchKnowledgeResponse(src *v11.SearchKnowledgeResponse) (*retrieval.SearchKnowledgeResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.SearchKnowledgeResponse)
	{
		if src.Hits != nil {
			dst.Hits = make([]*retrieval.SearchHit, len(src.Hits))
			for k, value := range src.Hits {
				v, err := decodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.Hits[k] = v
			}
		}
	}
	{
		if src.WikiHits != nil {
			dst.WikiHits = make([]*retrieval.SearchHit, len(src.WikiHits))
			for k, value := range src.WikiHits {
				v, err := decodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.WikiHits[k] = v
			}
		}
	}
	{
		if src.RawHits != nil {
			dst.RawHits = make([]*retrieval.SearchHit, len(src.RawHits))
			for k, value := range src.RawHits {
				v, err := decodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.RawHits[k] = v
			}
		}
	}
	{
		if src.ResolvedSources != nil {
			dst.ResolvedSources = make(map[string]*retrieval.ResolvedSource, len(src.ResolvedSources))
			for k, value := range src.ResolvedSources {
				v, err := decodeRetrievalService_ResolvedSource(value)
				if err != nil {
					return nil, err
				}
				dst.ResolvedSources[k] = v
			}
		}
	}
	{
		if src.ResolvedAssets != nil {
			dst.ResolvedAssets = make(map[string]*retrieval.GetRawAssetResponse, len(src.ResolvedAssets))
			for k, value := range src.ResolvedAssets {
				v, err := decodeRetrievalService_GetRawAssetResponse(value)
				if err != nil {
					return nil, err
				}
				dst.ResolvedAssets[k] = v
			}
		}
	}
	{
		v := src.RetrievalMode
		dst.RetrievalMode = v
	}
	{
		v, err := decodeRetrievalService_FactDecision(src.Decision)
		if err != nil {
			return nil, err
		}
		dst.Decision = v
	}
	return dst, nil
}
func encodeRetrievalService_SearchKnowledgeResponse(src *retrieval.SearchKnowledgeResponse) (*v11.SearchKnowledgeResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.SearchKnowledgeResponse)
	{
		if src.Hits != nil {
			dst.Hits = make([]*v11.SearchHit, len(src.Hits))
			for k, value := range src.Hits {
				v, err := encodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.Hits[k] = v
			}
		}
	}
	{
		if src.WikiHits != nil {
			dst.WikiHits = make([]*v11.SearchHit, len(src.WikiHits))
			for k, value := range src.WikiHits {
				v, err := encodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.WikiHits[k] = v
			}
		}
	}
	{
		if src.RawHits != nil {
			dst.RawHits = make([]*v11.SearchHit, len(src.RawHits))
			for k, value := range src.RawHits {
				v, err := encodeRetrievalService_SearchHit(value)
				if err != nil {
					return nil, err
				}
				dst.RawHits[k] = v
			}
		}
	}
	{
		if src.ResolvedSources != nil {
			dst.ResolvedSources = make(map[string]*v11.ResolvedSource, len(src.ResolvedSources))
			for k, value := range src.ResolvedSources {
				v, err := encodeRetrievalService_ResolvedSource(value)
				if err != nil {
					return nil, err
				}
				dst.ResolvedSources[k] = v
			}
		}
	}
	{
		if src.ResolvedAssets != nil {
			dst.ResolvedAssets = make(map[string]*v11.GetRawAssetResponse, len(src.ResolvedAssets))
			for k, value := range src.ResolvedAssets {
				v, err := encodeRetrievalService_GetRawAssetResponse(value)
				if err != nil {
					return nil, err
				}
				dst.ResolvedAssets[k] = v
			}
		}
	}
	{
		v := src.RetrievalMode
		dst.RetrievalMode = v
	}
	{
		v, err := encodeRetrievalService_FactDecision(src.Decision)
		if err != nil {
			return nil, err
		}
		dst.Decision = v
	}
	return dst, nil
}
func decodeRetrievalService_ShareMediaRequest(src *v11.ShareMediaRequest) (*retrieval.ShareMediaRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.ShareMediaRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Enabled
		dst.Enabled = v
	}
	return dst, nil
}
func encodeRetrievalService_ShareMediaRequest(src *retrieval.ShareMediaRequest) (*v11.ShareMediaRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ShareMediaRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.AssetId
		dst.AssetId = v
	}
	{
		v := src.Version
		dst.Version = v
	}
	{
		v := src.Enabled
		dst.Enabled = v
	}
	return dst, nil
}
func decodeRetrievalService_ShareMediaResponse(src *v11.ShareMediaResponse) (*retrieval.ShareMediaResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(retrieval.ShareMediaResponse)
	{
		v := src.Url
		dst.Url = v
	}
	return dst, nil
}
func encodeRetrievalService_ShareMediaResponse(src *retrieval.ShareMediaResponse) (*v11.ShareMediaResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v11.ShareMediaResponse)
	{
		v := src.Url
		dst.Url = v
	}
	return dst, nil
}
func (s *RetrievalService) SearchKnowledge(ctx context.Context, req *v11.SearchKnowledgeRequest) (*v11.SearchKnowledgeResponse, error) {
	input, err := decodeRetrievalService_SearchKnowledgeRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SearchKnowledge(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRetrievalService_SearchKnowledgeResponse(result)
}
func (s *RetrievalService) ReadRawSource(ctx context.Context, req *v11.ReadRawSourceRequest) (*v11.ReadRawSourceResponse, error) {
	input, err := decodeRetrievalService_ReadRawSourceRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ReadRawSource(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRetrievalService_ReadRawSourceResponse(result)
}
func (s *RetrievalService) GetRawFile(ctx context.Context, req *v11.GetRawFileRequest) (*v11.GetRawFileResponse, error) {
	input, err := decodeRetrievalService_GetRawFileRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.GetRawFile(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRetrievalService_GetRawFileResponse(result)
}
func (s *RetrievalService) GetRawAsset(ctx context.Context, req *v11.GetRawAssetRequest) (*v11.GetRawAssetResponse, error) {
	input, err := decodeRetrievalService_GetRawAssetRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.GetRawAsset(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRetrievalService_GetRawAssetResponse(result)
}
func (s *RetrievalService) ShareMedia(ctx context.Context, req *v11.ShareMediaRequest) (*v11.ShareMediaResponse, error) {
	input, err := decodeRetrievalService_ShareMediaRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ShareMedia(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRetrievalService_ShareMediaResponse(result)
}

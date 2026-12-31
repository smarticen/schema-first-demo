package service

import (
	context "context"
	v1 "example.com/wiki/api/source/v1"
	source "example.com/wiki/internal/domain/contracts/source"
)

func decodeSourceService_Classification(src *v1.Classification) (*source.Classification, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.Classification)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Topic
		dst.Topic = v
	}
	{
		v := src.EventId
		dst.EventId = v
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
		if src.Conditions != nil {
			dst.Conditions = make([]*source.ContextRow, len(src.Conditions))
			for k, value := range src.Conditions {
				v, err := decodeSourceService_ContextRow(value)
				if err != nil {
					return nil, err
				}
				dst.Conditions[k] = v
			}
		}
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
		v := src.Key
		dst.Key = v
	}
	{
		if src.AssertionKeys != nil {
			dst.AssertionKeys = make(map[string]string, len(src.AssertionKeys))
			for k, value := range src.AssertionKeys {
				v := value
				dst.AssertionKeys[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSourceService_Classification(src *source.Classification) (*v1.Classification, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.Classification)
	{
		v := src.SchemaId
		dst.SchemaId = v
	}
	{
		v := src.Topic
		dst.Topic = v
	}
	{
		v := src.EventId
		dst.EventId = v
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
		if src.Conditions != nil {
			dst.Conditions = make([]*v1.ContextRow, len(src.Conditions))
			for k, value := range src.Conditions {
				v, err := encodeSourceService_ContextRow(value)
				if err != nil {
					return nil, err
				}
				dst.Conditions[k] = v
			}
		}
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
		v := src.Key
		dst.Key = v
	}
	{
		if src.AssertionKeys != nil {
			dst.AssertionKeys = make(map[string]string, len(src.AssertionKeys))
			for k, value := range src.AssertionKeys {
				v := value
				dst.AssertionKeys[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSourceService_ClassifyDocumentRequest(src *v1.ClassifyDocumentRequest) (*source.ClassifyDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.ClassifyDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		if src.Targets != nil {
			dst.Targets = make([]*source.Classification, len(src.Targets))
			for k, value := range src.Targets {
				v, err := decodeSourceService_Classification(value)
				if err != nil {
					return nil, err
				}
				dst.Targets[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSourceService_ClassifyDocumentRequest(src *source.ClassifyDocumentRequest) (*v1.ClassifyDocumentRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ClassifyDocumentRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.BaseVersion
		dst.BaseVersion = v
	}
	{
		if src.Targets != nil {
			dst.Targets = make([]*v1.Classification, len(src.Targets))
			for k, value := range src.Targets {
				v, err := encodeSourceService_Classification(value)
				if err != nil {
					return nil, err
				}
				dst.Targets[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSourceService_ClassifyDocumentResponse(src *v1.ClassifyDocumentResponse) (*source.ClassifyDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.ClassifyDocumentResponse)
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func encodeSourceService_ClassifyDocumentResponse(src *source.ClassifyDocumentResponse) (*v1.ClassifyDocumentResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ClassifyDocumentResponse)
	{
		v := src.Version
		dst.Version = v
	}
	return dst, nil
}
func decodeSourceService_ConnectorItem(src *v1.ConnectorItem) (*source.ConnectorItem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.ConnectorItem)
	{
		v := src.ExternalId
		dst.ExternalId = v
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
		v := src.Container
		dst.Container = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func encodeSourceService_ConnectorItem(src *source.ConnectorItem) (*v1.ConnectorItem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ConnectorItem)
	{
		v := src.ExternalId
		dst.ExternalId = v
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
		v := src.Container
		dst.Container = v
	}
	{
		v := src.Kind
		dst.Kind = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func decodeSourceService_ConnectorProblem(src *v1.ConnectorProblem) (*source.ConnectorProblem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.ConnectorProblem)
	{
		v := src.ExternalId
		dst.ExternalId = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	return dst, nil
}
func encodeSourceService_ConnectorProblem(src *source.ConnectorProblem) (*v1.ConnectorProblem, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ConnectorProblem)
	{
		v := src.ExternalId
		dst.ExternalId = v
	}
	{
		v := src.Reason
		dst.Reason = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	return dst, nil
}
func decodeSourceService_ContextRow(src *v1.ContextRow) (*source.ContextRow, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.ContextRow)
	{
		v := src.Anchor
		dst.Anchor = v
	}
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
	return dst, nil
}
func encodeSourceService_ContextRow(src *source.ContextRow) (*v1.ContextRow, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ContextRow)
	{
		v := src.Anchor
		dst.Anchor = v
	}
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
	return dst, nil
}
func decodeSourceService_DescribeConnectorRequest(src *v1.DescribeConnectorRequest) (*source.DescribeConnectorRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.DescribeConnectorRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	return dst, nil
}
func encodeSourceService_DescribeConnectorRequest(src *source.DescribeConnectorRequest) (*v1.DescribeConnectorRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.DescribeConnectorRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	return dst, nil
}
func decodeSourceService_DescribeConnectorResponse(src *v1.DescribeConnectorResponse) (*source.DescribeConnectorResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.DescribeConnectorResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*source.ConnectorItem, len(src.Items))
			for k, value := range src.Items {
				v, err := decodeSourceService_ConnectorItem(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		if src.Issues != nil {
			dst.Issues = make([]*source.ConnectorProblem, len(src.Issues))
			for k, value := range src.Issues {
				v, err := decodeSourceService_ConnectorProblem(value)
				if err != nil {
					return nil, err
				}
				dst.Issues[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSourceService_DescribeConnectorResponse(src *source.DescribeConnectorResponse) (*v1.DescribeConnectorResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.DescribeConnectorResponse)
	{
		if src.Items != nil {
			dst.Items = make([]*v1.ConnectorItem, len(src.Items))
			for k, value := range src.Items {
				v, err := encodeSourceService_ConnectorItem(value)
				if err != nil {
					return nil, err
				}
				dst.Items[k] = v
			}
		}
	}
	{
		if src.Issues != nil {
			dst.Issues = make([]*v1.ConnectorProblem, len(src.Issues))
			for k, value := range src.Issues {
				v, err := encodeSourceService_ConnectorProblem(value)
				if err != nil {
					return nil, err
				}
				dst.Issues[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSourceService_PreviewWithdrawalRequest(src *v1.PreviewWithdrawalRequest) (*source.PreviewWithdrawalRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.PreviewWithdrawalRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	return dst, nil
}
func encodeSourceService_PreviewWithdrawalRequest(src *source.PreviewWithdrawalRequest) (*v1.PreviewWithdrawalRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.PreviewWithdrawalRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.SourceId
		dst.SourceId = v
	}
	return dst, nil
}
func decodeSourceService_PreviewWithdrawalResponse(src *v1.PreviewWithdrawalResponse) (*source.PreviewWithdrawalResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.PreviewWithdrawalResponse)
	{
		v := src.Documents
		dst.Documents = v
	}
	{
		v := src.Pages
		dst.Pages = v
	}
	{
		v := src.Media
		dst.Media = v
	}
	{
		v := src.Entries
		dst.Entries = v
	}
	{
		if src.AffectedTitles != nil {
			dst.AffectedTitles = make([]string, len(src.AffectedTitles))
			for k, value := range src.AffectedTitles {
				v := value
				dst.AffectedTitles[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSourceService_PreviewWithdrawalResponse(src *source.PreviewWithdrawalResponse) (*v1.PreviewWithdrawalResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.PreviewWithdrawalResponse)
	{
		v := src.Documents
		dst.Documents = v
	}
	{
		v := src.Pages
		dst.Pages = v
	}
	{
		v := src.Media
		dst.Media = v
	}
	{
		v := src.Entries
		dst.Entries = v
	}
	{
		if src.AffectedTitles != nil {
			dst.AffectedTitles = make([]string, len(src.AffectedTitles))
			for k, value := range src.AffectedTitles {
				v := value
				dst.AffectedTitles[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSourceService_SyncSourceRequest(src *v1.SyncSourceRequest) (*source.SyncSourceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.SyncSourceRequest)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.FullSync
		dst.FullSync = v
	}
	return dst, nil
}
func encodeSourceService_SyncSourceRequest(src *source.SyncSourceRequest) (*v1.SyncSourceRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SyncSourceRequest)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.FullSync
		dst.FullSync = v
	}
	return dst, nil
}
func decodeSourceService_SyncSourceResponse(src *v1.SyncSourceResponse) (*source.SyncSourceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(source.SyncSourceResponse)
	{
		v := src.SyncCursor
		dst.SyncCursor = v
	}
	{
		v := src.SyncedCount
		dst.SyncedCount = v
	}
	return dst, nil
}
func encodeSourceService_SyncSourceResponse(src *source.SyncSourceResponse) (*v1.SyncSourceResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SyncSourceResponse)
	{
		v := src.SyncCursor
		dst.SyncCursor = v
	}
	{
		v := src.SyncedCount
		dst.SyncedCount = v
	}
	return dst, nil
}
func (s *SourceService) SyncSource(ctx context.Context, req *v1.SyncSourceRequest) (*v1.SyncSourceResponse, error) {
	input, err := decodeSourceService_SyncSourceRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.SyncSource(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSourceService_SyncSourceResponse(result)
}
func (s *SourceService) ClassifyDocument(ctx context.Context, req *v1.ClassifyDocumentRequest) (*v1.ClassifyDocumentResponse, error) {
	input, err := decodeSourceService_ClassifyDocumentRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ClassifyDocument(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSourceService_ClassifyDocumentResponse(result)
}
func (s *SourceService) DescribeConnector(ctx context.Context, req *v1.DescribeConnectorRequest) (*v1.DescribeConnectorResponse, error) {
	input, err := decodeSourceService_DescribeConnectorRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.DescribeConnector(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSourceService_DescribeConnectorResponse(result)
}
func (s *SourceService) PreviewWithdrawal(ctx context.Context, req *v1.PreviewWithdrawalRequest) (*v1.PreviewWithdrawalResponse, error) {
	input, err := decodeSourceService_PreviewWithdrawalRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.PreviewWithdrawal(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSourceService_PreviewWithdrawalResponse(result)
}

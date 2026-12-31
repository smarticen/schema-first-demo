package domain

import (
	"context"
	"errors"
	contract3 "example.com/wiki/internal/domain/contracts/retrieval"
	contract1 "example.com/wiki/internal/domain/contracts/source"
	contract0 "example.com/wiki/internal/domain/contracts/space"
	contract2 "example.com/wiki/internal/domain/contracts/wiki_page"
)

type transactionHandlers interface {
	ApplyRevokeAgentToken(context.Context, *contract0.RevokeAgentTokenRequest, *contract0.RevokeAgentTokenResponse) error
	ApplyClassifyDocument(context.Context, *contract1.ClassifyDocumentRequest, *contract1.ClassifyDocumentResponse) error
	ApplyDescribeConnector(context.Context, *contract1.DescribeConnectorRequest, *contract1.DescribeConnectorResponse) error
	ApplyPreviewWithdrawal(context.Context, *contract1.PreviewWithdrawalRequest, *contract1.PreviewWithdrawalResponse) error
	ApplyListCaseReviews(context.Context, *contract2.ListCaseReviewsRequest, *contract2.ListCaseReviewsResponse) error
	ApplyShareMedia(context.Context, *contract3.ShareMediaRequest, *contract3.ShareMediaResponse) error
}

// TransactionEffects supplies the selected RPCs to an embedding application.
type TransactionEffects struct {
	tx  Transaction
	app transactionHandlers
}

func BindTransactionEffects(tx Transaction, app transactionHandlers) TransactionEffects {
	return TransactionEffects{tx: tx, app: app}
}

// Commit can fail after the application has populated the reply.
func applyTransaction[I, O any](ctx context.Context, tx Transaction, req *I, apply func(context.Context, *I, *O) error) (*O, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, errors.New("missing transaction request")
	}
	out := new(O)
	err := tx.InTx(ctx, func(ctx context.Context) error {
		if err := apply(ctx, req, out); err != nil {
			return err
		}
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (e TransactionEffects) RevokeAgentToken(ctx context.Context, req *contract0.RevokeAgentTokenRequest) (*contract0.RevokeAgentTokenResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyRevokeAgentToken)
}

func (e TransactionEffects) ClassifyDocument(ctx context.Context, req *contract1.ClassifyDocumentRequest) (*contract1.ClassifyDocumentResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyClassifyDocument)
}

func (e TransactionEffects) DescribeConnector(ctx context.Context, req *contract1.DescribeConnectorRequest) (*contract1.DescribeConnectorResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyDescribeConnector)
}

func (e TransactionEffects) PreviewWithdrawal(ctx context.Context, req *contract1.PreviewWithdrawalRequest) (*contract1.PreviewWithdrawalResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyPreviewWithdrawal)
}

func (e TransactionEffects) ListCaseReviews(ctx context.Context, req *contract2.ListCaseReviewsRequest) (*contract2.ListCaseReviewsResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyListCaseReviews)
}

func (e TransactionEffects) ShareMedia(ctx context.Context, req *contract3.ShareMediaRequest) (*contract3.ShareMediaResponse, error) {
	if e.tx == nil || e.app == nil {
		return nil, ErrEffectUnavailable
	}
	return applyTransaction(ctx, e.tx, req, e.app.ApplyShareMedia)
}

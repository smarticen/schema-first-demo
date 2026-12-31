package service

import (
	retrievalv1 "example.com/wiki/api/retrieval/v1"
	"example.com/wiki/internal/domain"
)

type RetrievalService struct {
	retrievalv1.UnimplementedRetrievalServiceServer
	app domain.Application
}

func NewRetrievalService(app domain.Application) *RetrievalService {
	return &RetrievalService{app: app}
}

package service

import (
	refreshv1 "example.com/wiki/api/refresh/v1"
	"example.com/wiki/internal/domain"
)

type RefreshService struct {
	refreshv1.UnimplementedRefreshServiceServer
	app domain.Application
}

func NewRefreshService(app domain.Application) *RefreshService {
	return &RefreshService{app: app}
}

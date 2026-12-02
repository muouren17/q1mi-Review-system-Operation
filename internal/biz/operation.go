package biz

import (
	"context"
	"log/slog"
	"time"
)

type Operation struct {
	Title     string
	Content   string
	Completed bool
	Status    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TodoRepo is a todo repo.
type OperationRepo interface {
	AuditAppeal(context.Context, *AuditAppealParam) (int64, int32, error)
}

type OperationUsecase struct {
	repo   OperationRepo
	logger *slog.Logger
}

func NewBusinessUsecase(repo OperationRepo, logger *slog.Logger) *OperationUsecase {
	return &OperationUsecase{repo: repo, logger: logger}
}

func (uc *OperationUsecase) CreateAudit(ctx context.Context, param *AuditAppealParam) (int64, int32, error) {
	uc.logger.DebugContext(ctx, "[biz] CreateAudit")
	return uc.repo.AuditAppeal(ctx, param)
}

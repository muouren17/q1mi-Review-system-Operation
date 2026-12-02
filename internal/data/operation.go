package data

import (
	"context"

	"operation-service/internal/biz"

	reviewv1 "github.com/muouren17/evaluation-apis/api/review/v1"
)

type OperationRepo struct {
	data *Data
}

func NewOperationRepo(data *Data) biz.OperationRepo {
	return &OperationRepo{data: data}
}

func (r *OperationRepo) AuditAppeal(ctx context.Context, param *biz.AuditAppealParam) (int64, int32, error) {
	reply, err := r.data.reviewClient.AuditAppeal(ctx, &reviewv1.AuditAppealRequest{
		AppealID: param.AppealID,
		ReviewID: param.ReviewID,
		Status:   param.Status,
		OpUser:   param.OpUser,
		OpReason: param.OpReason,
	})
	if err != nil {
		return 0, 0, err
	}
	return reply.GetAppealID(), reply.GetStatus(), nil
}

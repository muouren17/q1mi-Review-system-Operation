package service

import (
	"context"

	pb "operation-service/api/operation/v1"
	"operation-service/internal/biz"
)

type OperationService struct {
	pb.UnimplementedOperationServer
	uc *biz.OperationUsecase
}

func NewOperationService(uc *biz.OperationUsecase) *OperationService {
	return &OperationService{uc: uc}
}

func (s *OperationService) AuditAppeal(ctx context.Context, req *pb.AuditAppealRequest) (*pb.AuditAppealReply, error) {
	param := &biz.AuditAppealParam{
		AppealID: req.AppealID,
		ReviewID: req.ReviewID,
		Status:   req.Status,
		OpUser:   req.OpUser,
		OpReason: req.OpReason,
	}
	appealID, status, err := s.uc.CreateAudit(ctx, param)
	if err != nil {
		return nil, err
	}
	return &pb.AuditAppealReply{AppealID: appealID, Status: status}, nil
}

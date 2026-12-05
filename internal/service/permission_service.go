package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	basev1 "github.com/lamquangmanh/protobuf/gen/go/proto/base/v1"
	"go-api/internal/repository"
	"go-api/pkg/utils"
)

type PermissionService struct {
	q *repository.Queries
}

func NewPermissionService(q *repository.Queries) *PermissionService {
	return &PermissionService{q: q}
}

func (s *PermissionService) Get(ctx context.Context, id uuid.UUID) (*repository.Permission, error) {
	return s.q.GetPermission(ctx, id)
}

func (s *PermissionService) List(ctx context.Context, limit, offset int32, rawFilters []*basev1.Filter, rawSorts []*basev1.Sort) ([]*repository.Permission, int64, error) {
	cfg, ok := utils.GetTableQueryConfig(utils.TablePermissions)
	if !ok {
		return nil, 0, fmt.Errorf("missing permission query configuration")
	}
	filters, err := utils.NormalizeFilters(rawFilters, cfg, 10)
	if err != nil {
		return nil, 0, err
	}
	sorts, err := utils.NormalizeSorts(rawSorts, cfg, 5)
	if err != nil {
		return nil, 0, err
	}
	listSQL, listArgs, countSQL, countArgs := utils.BuildListAndCountQueries(cfg, sorts, filters, limit, offset)
	return s.q.ListPermissionsByDynamicQuery(ctx, listSQL, listArgs, countSQL, countArgs)
}

func (s *PermissionService) Create(ctx context.Context, roleID, resourceID, actionID uuid.UUID, actor string) (*repository.Permission, error) {
	if err := s.validate(ctx, roleID, resourceID, actionID); err != nil {
		return nil, err
	}
	return s.q.InsertPermission(ctx, repository.InsertPermissionParams{
		RoleID: roleID, ResourceID: resourceID, ActionID: actionID,
		CreatedUserID: pgtype.Text{String: actor, Valid: actor != ""},
		UpdatedUserID: pgtype.Text{String: actor, Valid: actor != ""},
	})
}

func (s *PermissionService) Update(ctx context.Context, id, roleID, resourceID, actionID uuid.UUID, actor string) (*repository.Permission, error) {
	if err := s.validate(ctx, roleID, resourceID, actionID); err != nil {
		return nil, err
	}
	return s.q.UpdatePermission(ctx, repository.UpdatePermissionParams{
		PermissionID: id, RoleID: roleID, ResourceID: resourceID, ActionID: actionID,
		UpdatedUserID: pgtype.Text{String: actor, Valid: actor != ""},
	})
}

func (s *PermissionService) validate(ctx context.Context, roleID, resourceID, actionID uuid.UUID) error {
	if _, err := s.q.GetRole(ctx, roleID); err != nil {
		return fmt.Errorf("permission role %s: %w", roleID, err)
	}
	return validatePermissionAction(ctx, s.q, resourceID, actionID)
}

func (s *PermissionService) Delete(ctx context.Context, id uuid.UUID, actor string) error {
	_, err := s.q.DeletePermission(ctx, repository.DeletePermissionParams{
		PermissionID: id, DeletedUserID: pgtype.Text{String: actor, Valid: actor != ""},
	})
	return err
}

func (s *PermissionService) EffectiveByUser(ctx context.Context, userID uuid.UUID) ([]*repository.ListEffectiveActionsByUserRow, error) {
	return s.q.ListEffectiveActionsByUser(ctx, userID)
}

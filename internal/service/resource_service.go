package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-api/internal/repository"
	"go-api/pkg/constants"
	"go-api/pkg/utils"

	basev1 "github.com/lamquangmanh/protobuf/gen/go/proto/base/v1"
	errorv1 "github.com/lamquangmanh/protobuf/gen/go/proto/error/v1"
)

type ResourceService struct {
	q    *repository.Queries
	pool *pgxpool.Pool
}

func NewResourceService(q *repository.Queries, pool *pgxpool.Pool) *ResourceService {
	return &ResourceService{q: q, pool: pool}
}

type ResourceActionInput struct {
	ID          string
	Name        string
	Description string
	RequestType repository.RequestType
	URL         string
	Method      string
}

type resourceActionUpdate struct {
	id     uuid.UUID
	action ResourceActionInput
}

func reconcileResourceActions(oldActions []*repository.Action, inputs []ResourceActionInput) ([]resourceActionUpdate, []ResourceActionInput, []uuid.UUID, []*errorv1.ErrorItem) {
	remaining := make(map[uuid.UUID]struct{}, len(oldActions))
	for _, action := range oldActions {
		remaining[action.ActionID] = struct{}{}
	}

	var updates []resourceActionUpdate
	var creates []ResourceActionInput
	for _, action := range inputs {
		if strings.TrimSpace(action.Name) == "" {
			return nil, nil, nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrActionNameRequired)}
		}
		if strings.TrimSpace(action.ID) == "" {
			creates = append(creates, action)
			continue
		}
		id, err := uuid.Parse(strings.TrimSpace(action.ID))
		if err != nil {
			return nil, nil, nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidActionIDFormat)}
		}
		if _, ok := remaining[id]; !ok {
			return nil, nil, nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceAction.Messagef(id.String()))}
		}
		delete(remaining, id)
		updates = append(updates, resourceActionUpdate{id: id, action: action})
	}

	deletes := make([]uuid.UUID, 0, len(remaining))
	for _, action := range oldActions {
		if _, ok := remaining[action.ActionID]; ok {
			deletes = append(deletes, action.ActionID)
		}
	}
	return updates, creates, deletes, nil
}

type CreateResourceInput struct {
	Name        string
	ModuleID    string
	Actions     []ResourceActionInput
	ActorUserID string
}

type UpdateResourceInput struct {
	ID          string
	Name        string
	ModuleID    string
	Actions     []ResourceActionInput
	ActorUserID string
}

type ListResourcesInput struct {
	Limit   int32
	Offset  int32
	Sorts   []*basev1.Sort
	Filters []*basev1.Filter
}

func (s *ResourceService) CreateResource(ctx context.Context, in CreateResourceInput) (*repository.Resource, []*errorv1.ErrorItem) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceNameRequired)}
	}
	mid, err := uuid.Parse(strings.TrimSpace(in.ModuleID))
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceModuleID)}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrBeginTransaction.Messagef(err.Error()))}
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	item, err := q.InsertResource(ctx, repository.InsertResourceParams{
		Name:          name,
		ModuleID:      mid,
		CreatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
		UpdatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
	})
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrCreateResourceInternal.Messagef(err.Error()))}
	}

	for _, action := range in.Actions {
		aName := strings.TrimSpace(action.Name)
		if aName == "" {
			continue
		}
		reqType := action.RequestType
		if reqType == "" {
			reqType = repository.RequestTypeVIEW
		}
		desc := strings.TrimSpace(action.Description)
		if _, err := q.InsertAction(ctx, repository.InsertActionParams{
			ResourceID:    item.ResourceID,
			Name:          aName,
			Description:   pgtype.Text{String: desc, Valid: desc != ""},
			RequestType:   reqType,
			Url:           strings.TrimSpace(action.URL),
			Method:        strings.TrimSpace(action.Method),
			CreatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
			UpdatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
		}); err != nil {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrCreateResourceActionInternal.Messagef(err.Error()))}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrCommitTransaction.Messagef(err.Error()))}
	}
	return item, nil
}

func (s *ResourceService) GetResource(ctx context.Context, id string) (*repository.Resource, []*errorv1.ErrorItem) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceIDRequired)}
	}
	rid, err := uuid.Parse(id)
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceIDFormat)}
	}
	item, err := s.q.GetResource(ctx, rid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceNotFound.Messagef(id))}
		}
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrGetResourceInternal.Messagef(err.Error()))}
	}
	return item, nil
}

func (s *ResourceService) UpdateResource(ctx context.Context, in UpdateResourceInput) (*repository.Resource, []*errorv1.ErrorItem) {
	in.ID = strings.TrimSpace(in.ID)
	if in.ID == "" {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceIDRequired)}
	}
	rid, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceIDFormat)}
	}
	mid, err := uuid.Parse(strings.TrimSpace(in.ModuleID))
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceModuleID)}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceNameRequired)}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrBeginTransaction.Messagef(err.Error()))}
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	item, err := q.UpdateResource(ctx, repository.UpdateResourceParams{
		ResourceID:    rid,
		Name:          name,
		ModuleID:      mid,
		UpdatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceNotFound.Messagef(in.ID))}
		}
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrUpdateResourceInternal.Messagef(err.Error()))}
	}

	oldActions, err := q.ListAllActionsByResource(ctx, rid)
	if err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrListOldActionsInternal.Messagef(err.Error()))}
	}
	updates, creates, deletes, actionErrors := reconcileResourceActions(oldActions, in.Actions)
	if actionErrors != nil {
		return nil, actionErrors
	}
	for _, actionID := range deletes {
		if _, err := q.DeleteAction(ctx, repository.DeleteActionParams{
			ActionID:      actionID,
			DeletedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
		}); err != nil {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrDeleteOldActionInternal.Messagef(err.Error()))}
		}
	}

	for _, update := range updates {
		action := update.action
		reqType := action.RequestType
		if reqType == "" {
			reqType = repository.RequestTypeVIEW
		}
		desc := strings.TrimSpace(action.Description)
		if _, err := q.UpdateAction(ctx, repository.UpdateActionParams{
			ActionID:      update.id,
			ResourceID:    rid,
			Name:          strings.TrimSpace(action.Name),
			Description:   pgtype.Text{String: desc, Valid: desc != ""},
			RequestType:   reqType,
			Url:           strings.TrimSpace(action.URL),
			Method:        strings.TrimSpace(action.Method),
			UpdatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
		}); err != nil {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrUpdateActionInternal.Messagef(err.Error()))}
		}
	}

	for _, action := range creates {
		reqType := action.RequestType
		if reqType == "" {
			reqType = repository.RequestTypeVIEW
		}
		desc := strings.TrimSpace(action.Description)
		if _, err := q.InsertAction(ctx, repository.InsertActionParams{
			ResourceID:    rid,
			Name:          strings.TrimSpace(action.Name),
			Description:   pgtype.Text{String: desc, Valid: desc != ""},
			RequestType:   reqType,
			Url:           strings.TrimSpace(action.URL),
			Method:        strings.TrimSpace(action.Method),
			CreatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
			UpdatedUserID: pgtype.Text{String: in.ActorUserID, Valid: strings.TrimSpace(in.ActorUserID) != ""},
		}); err != nil {
			return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInsertActionInternal.Messagef(err.Error()))}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrCommitTransaction.Messagef(err.Error()))}
	}
	return item, nil
}

func (s *ResourceService) DeleteResource(ctx context.Context, id string, actorUserID string) []*errorv1.ErrorItem {
	id = strings.TrimSpace(id)
	if id == "" {
		return []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceIDRequired)}
	}
	rid, err := uuid.Parse(id)
	if err != nil {
		return []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrInvalidResourceIDFormat)}
	}
	if _, err := s.q.DeleteResource(ctx, repository.DeleteResourceParams{
		ResourceID:    rid,
		DeletedUserID: pgtype.Text{String: actorUserID, Valid: strings.TrimSpace(actorUserID) != ""},
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrResourceNotFound.Messagef(id))}
		}
		return []*errorv1.ErrorItem{utils.ErrMsg(constants.ErrDeleteResourceInternal.Messagef(err.Error()))}
	}
	return nil
}

// ListResources returns paginated resources with reusable sort/filter validation.
func (s *ResourceService) ListResources(ctx context.Context, in ListResourcesInput) ([]*repository.Resource, int64, int32, int32, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := in.Offset
	if offset < 0 {
		offset = 0
	}

	cfg, ok := utils.GetTableQueryConfig(utils.TableResources)
	if !ok {
		return nil, 0, 0, 0, constants.ErrMissingResourcesQueryConfig.Status()
	}
	sorts, err := utils.NormalizeSorts(in.Sorts, cfg, 5)
	if err != nil {
		return nil, 0, 0, 0, constants.ErrInvalidResourceSort.Statusf(err)
	}
	filters, err := utils.NormalizeFilters(in.Filters, cfg, 10)
	if err != nil {
		return nil, 0, 0, 0, constants.ErrInvalidResourceFilter.Statusf(err)
	}

	listSQL, listArgs, countSQL, countArgs := utils.BuildListAndCountQueries(cfg, sorts, filters, limit, offset)
	items, total, err := s.q.ListResourcesByDynamicQuery(ctx, repository.DynamicResourceListParams{
		ListSQL:   listSQL,
		ListArgs:  listArgs,
		CountSQL:  countSQL,
		CountArgs: countArgs,
	})
	if err != nil {
		return nil, 0, 0, 0, constants.ErrListResourcesInternal.Statusf(err)
	}

	return items, total, limit, offset, nil
}

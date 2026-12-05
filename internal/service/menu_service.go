package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-api/internal/repository"
)

type MenuRow struct {
	ID         uuid.UUID
	ParentID   uuid.NullUUID
	Name       string
	Icon       string
	ResourceID uuid.NullUUID
	Order      int32
	Active     bool
}

type menuQueries interface {
	IsAdministratorByUser(context.Context, uuid.UUID) (bool, error)
	ListEffectiveActionsByUser(context.Context, uuid.UUID) ([]*repository.ListEffectiveActionsByUserRow, error)
	ListMenuItems(context.Context) ([]*repository.ListMenuItemsRow, error)
	GetMenuResourceViewAction(context.Context, uuid.UUID) (*repository.GetMenuResourceViewActionRow, error)
}

type MenuService struct {
	q    menuQueries
	pool *pgxpool.Pool
}

func NewMenuService(q *repository.Queries, pool *pgxpool.Pool) *MenuService {
	return &MenuService{q: q, pool: pool}
}

type MenuNode struct {
	ID          string
	Name        string
	URL         string
	Icon        string
	Description string
	Children    []MenuNode
}

func (s *MenuService) GetSuperMenus(ctx context.Context, userID string) ([]MenuNode, error) {
	user, err := uuid.Parse(userID)
	if err != nil {
		return nil, errors.New("invalid user id")
	}
	admin, err := s.q.IsAdministratorByUser(ctx, user)
	if err != nil {
		return nil, err
	}
	actions, err := s.q.ListEffectiveActionsByUser(ctx, user)
	if err != nil {
		return nil, err
	}
	viewActions := make(map[uuid.UUID]struct{})
	for _, action := range actions {
		if action.RequestType == repository.RequestTypeVIEW && action.Url != "" {
			viewActions[action.ActionID] = struct{}{}
		}
	}
	rows, err := s.q.ListMenuItems(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*MenuNode)
	children := make(map[uuid.UUID][]uuid.UUID)
	roots := make([]uuid.UUID, 0)
	for _, row := range rows {
		if !row.Active {
			continue
		}
		icon := ""
		if row.Icon.Valid {
			icon = row.Icon.String
		}
		node := &MenuNode{ID: row.MenuItemID.String(), Name: row.Name, Icon: icon, Description: row.Description}
		if row.ResourceID.Valid {
			action, err := s.q.GetMenuResourceViewAction(ctx, row.MenuItemID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				return nil, err
			}
			if _, allowed := viewActions[action.ActionID]; !allowed && !admin {
				continue
			}
			node.URL = action.Url
		}
		byID[row.MenuItemID] = node
		if row.ParentID.Valid {
			children[row.ParentID.Bytes] = append(children[row.ParentID.Bytes], row.MenuItemID)
		} else {
			roots = append(roots, row.MenuItemID)
		}
	}
	var build func(uuid.UUID) (MenuNode, bool)
	build = func(id uuid.UUID) (MenuNode, bool) {
		node := *byID[id]
		for _, childID := range children[id] {
			if child, visible := build(childID); visible {
				node.Children = append(node.Children, child)
			}
		}
		return node, node.URL != "" || len(node.Children) > 0
	}
	filtered := make([]MenuNode, 0, len(roots))
	for _, rootID := range roots {
		if root, visible := build(rootID); visible {
			filtered = append(filtered, root)
		}
	}
	return filtered, nil
}

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go-api/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MenuItemInput struct {
	ID, ParentID, Name, Icon, ResourceID, Actor string
	Description                                 *string
	Order                                       int32
	Active                                      bool
}

func optionalUUID(value string) (pgtype.UUID, error) {
	if value == "" {
		return pgtype.UUID{}, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, status.Error(codes.InvalidArgument, "invalid identifier")
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func (s *MenuService) SaveMenuItem(ctx context.Context, in MenuItemInput, update bool) (*repository.MenuItem, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 || in.Order < 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid menu name or order")
	}
	description := ""
	if in.Description != nil {
		description = strings.TrimSpace(*in.Description)
		if !utf8.ValidString(description) || utf8.RuneCountInString(description) > 500 {
			return nil, status.Error(codes.InvalidArgument, "menu description must not exceed 500 characters")
		}
	}
	parent, err := optionalUUID(in.ParentID)
	if err != nil {
		return nil, err
	}
	resource, err := optionalUUID(in.ResourceID)
	if err != nil {
		return nil, err
	}
	id := uuid.Nil
	if update {
		id, err = uuid.Parse(in.ID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid menu id")
		}
	}
	if !parent.Valid && resource.Valid {
		return nil, status.Error(codes.InvalidArgument, "root menus cannot reference a resource")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	var existing *repository.MenuItem
	if update {
		existing, err = q.GetMenuItem(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "menu item not found")
		}
		if err != nil {
			return nil, err
		}
		if in.Description == nil {
			description = existing.Description
		}
		if resource.Valid {
			hasChildren, err := q.HasMenuChildren(ctx, pgtype.UUID{Bytes: id, Valid: true})
			if err != nil {
				return nil, err
			}
			if hasChildren {
				return nil, status.Error(codes.InvalidArgument, "menu with children cannot reference a resource")
			}
		}
	}
	visited := map[uuid.UUID]bool{}
	for current := parent; current.Valid; {
		parentID := uuid.UUID(current.Bytes)
		if parentID == id || visited[parentID] {
			return nil, status.Error(codes.InvalidArgument, "menu parent creates a cycle")
		}
		visited[parentID] = true
		item, err := q.GetMenuItem(ctx, parentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.InvalidArgument, "parent menu not found")
		}
		if err != nil {
			return nil, err
		}
		if item.ResourceID.Valid {
			return nil, status.Error(codes.InvalidArgument, "a resource menu cannot contain children")
		}
		current = item.ParentID
	}
	if resource.Valid {
		sameResource := existing != nil && existing.ResourceID == resource
		if in.Active || !sameResource {
			if err := validateMenuResource(ctx, q, uuid.UUID(resource.Bytes)); err != nil {
				return nil, err
			}
		}
	}
	icon := pgtype.Text{String: strings.TrimSpace(in.Icon), Valid: strings.TrimSpace(in.Icon) != ""}
	actor := pgtype.Text{String: in.Actor, Valid: in.Actor != ""}
	var result *repository.MenuItem
	if update {
		result, err = q.UpdateMenuItem(ctx, repository.UpdateMenuItemParams{
			MenuItemID: id, ParentID: parent, Name: name, Icon: icon, ResourceID: resource,
			MenuOrder: in.Order, Active: in.Active, UpdatedUserID: actor, Description: description,
		})
	} else {
		result, err = q.InsertMenuItem(ctx, repository.InsertMenuItemParams{
			ParentID: parent, Name: name, Icon: icon, ResourceID: resource,
			MenuOrder: in.Order, Active: in.Active, CreatedUserID: actor, Description: description,
		})
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func validateMenuResource(ctx context.Context, q *repository.Queries, resource uuid.UUID) error {
	defaultView, err := q.GetResourceDefaultView(ctx, resource)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !defaultView.ActionID.Valid) {
		return status.Error(codes.InvalidArgument, "resource has no default VIEW action")
	}
	if err != nil {
		return err
	}
	action, err := q.GetAction(ctx, uuid.UUID(defaultView.ActionID.Bytes))
	if errors.Is(err, pgx.ErrNoRows) {
		return status.Error(codes.InvalidArgument, "default VIEW action is unavailable")
	}
	if err != nil {
		return err
	}
	if action.ResourceID != resource || action.RequestType != repository.RequestTypeVIEW || strings.TrimSpace(action.Url) == "" {
		return status.Error(codes.InvalidArgument, "invalid default VIEW action")
	}
	if _, err := q.GetResource(ctx, resource); errors.Is(err, pgx.ErrNoRows) {
		return status.Error(codes.InvalidArgument, "resource is unavailable")
	} else if err != nil {
		return err
	}
	return nil
}

func (s *MenuService) DeleteMenuItem(ctx context.Context, id, actor string) error {
	itemID, err := uuid.Parse(id)
	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid menu id")
	}
	count, err := repository.New(s.pool).DeleteMenuItemTree(ctx, repository.DeleteMenuItemTreeParams{
		MenuItemID: itemID, DeletedUserID: pgtype.Text{String: actor, Valid: actor != ""},
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return status.Error(codes.NotFound, "menu item not found")
	}
	return nil
}

func (s *MenuService) GetDefaultView(ctx context.Context, resourceID string) (string, error) {
	resource, err := uuid.Parse(resourceID)
	if err != nil {
		return "", status.Error(codes.InvalidArgument, "invalid resource id")
	}
	q := repository.New(s.pool)
	if _, err := q.GetResource(ctx, resource); err != nil {
		return "", err
	}
	view, err := q.GetResourceDefaultView(ctx, resource)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !view.ActionID.Valid) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return uuid.UUID(view.ActionID.Bytes).String(), nil
}

func (s *MenuService) SetDefaultView(ctx context.Context, resourceID, actionID, actor string) error {
	resource, err := uuid.Parse(resourceID)
	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid resource id")
	}
	action, err := optionalUUID(actionID)
	if err != nil {
		return err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	if _, err := q.GetResource(ctx, resource); err != nil {
		return fmt.Errorf("load resource: %w", err)
	}
	if action.Valid {
		item, err := q.GetAction(ctx, uuid.UUID(action.Bytes))
		if errors.Is(err, pgx.ErrNoRows) {
			return status.Error(codes.InvalidArgument, "action not found")
		}
		if err != nil {
			return err
		}
		if item.ResourceID != resource || item.RequestType != repository.RequestTypeVIEW || strings.TrimSpace(item.Url) == "" {
			return status.Error(codes.InvalidArgument, "action must be a VIEW with URL on this resource")
		}
	}
	if err := q.SetResourceDefaultView(ctx, repository.SetResourceDefaultViewParams{
		ResourceID: resource, ActionID: action, UpdatedUserID: pgtype.Text{String: actor, Valid: actor != ""},
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *MenuService) ListMenuItems(ctx context.Context) ([]*repository.ListMenuItemsRow, error) {
	return s.q.ListMenuItems(ctx)
}

func (s *MenuService) ReorderMenuItems(ctx context.Context, parentID string, menuIDs []string, actor string) error {
	parent, err := optionalUUID(parentID)
	if err != nil {
		return err
	}
	if len(menuIDs) == 0 {
		return status.Error(codes.InvalidArgument, "menu order must contain siblings")
	}
	ids := make([]uuid.UUID, len(menuIDs))
	seen := make(map[uuid.UUID]bool, len(menuIDs))
	for index, value := range menuIDs {
		id, err := uuid.Parse(value)
		if err != nil || seen[id] {
			return status.Error(codes.InvalidArgument, "invalid or duplicate menu id")
		}
		seen[id] = true
		ids[index] = id
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	siblings, err := q.LockMenuSiblings(ctx, parent)
	if err != nil {
		return err
	}
	if len(siblings) != len(ids) {
		return status.Error(codes.Aborted, "menu list changed; reload before reordering")
	}
	for _, id := range siblings {
		if !seen[id] {
			return status.Error(codes.InvalidArgument, "menu order must contain only siblings from this parent")
		}
	}
	for index, id := range ids {
		if err := q.UpdateMenuOrder(ctx, repository.UpdateMenuOrderParams{
			MenuItemID: id, MenuOrder: int32(index),
			UpdatedUserID: pgtype.Text{String: actor, Valid: actor != ""},
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

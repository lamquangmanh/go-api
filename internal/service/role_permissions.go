package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go-api/internal/repository"
)

type rolePermissionKey struct {
	resource uuid.UUID
	action   uuid.UUID
}

func replaceRolePermissions(ctx context.Context, q *repository.Queries, roleID uuid.UUID, inputs []RolePermissionInput, actor string) error {
	desired := make(map[rolePermissionKey]struct{}, len(inputs))
	for _, input := range inputs {
		resource, err := uuid.Parse(strings.TrimSpace(input.ResourceID))
		if err != nil {
			return fmt.Errorf("invalid permission resource: %w", err)
		}
		action, err := uuid.Parse(strings.TrimSpace(input.ActionID))
		if err != nil {
			return fmt.Errorf("invalid permission action: %w", err)
		}
		key := rolePermissionKey{resource, action}
		if _, exists := desired[key]; exists {
			return fmt.Errorf("duplicate permission for action %s", action)
		}
		if err := validatePermissionAction(ctx, q, resource, action); err != nil {
			return err
		}
		desired[key] = struct{}{}
	}

	current, err := q.ListPermissionsByRole(ctx, repository.ListPermissionsByRoleParams{RoleID: roleID, Limit: math.MaxInt32})
	if err != nil {
		return fmt.Errorf("list role permissions: %w", err)
	}
	actorID := pgtype.Text{String: actor, Valid: strings.TrimSpace(actor) != ""}
	for _, permission := range current {
		key := rolePermissionKey{permission.ResourceID, permission.ActionID}
		if _, keep := desired[key]; keep {
			delete(desired, key)
			continue
		}
		if _, err := q.DeletePermission(ctx, repository.DeletePermissionParams{PermissionID: permission.PermissionID, DeletedUserID: actorID}); err != nil {
			return fmt.Errorf("remove role permission: %w", err)
		}
	}
	for key := range desired {
		if _, err := q.InsertPermission(ctx, repository.InsertPermissionParams{
			RoleID: roleID, ResourceID: key.resource, ActionID: key.action,
			CreatedUserID: actorID, UpdatedUserID: actorID,
		}); err != nil {
			return fmt.Errorf("add role permission: %w", err)
		}
	}
	return nil
}

func validatePermissionAction(ctx context.Context, q *repository.Queries, resource, action uuid.UUID) error {
	if _, err := q.GetResource(ctx, resource); err != nil {
		return fmt.Errorf("permission resource %s: %w", resource, err)
	}
	item, err := q.GetAction(ctx, action)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("permission action %s not found", action)
		}
		return fmt.Errorf("load permission action: %w", err)
	}
	if item.ResourceID != resource {
		return fmt.Errorf("action %s does not belong to resource %s", action, resource)
	}
	return nil
}

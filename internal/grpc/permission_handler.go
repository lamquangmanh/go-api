package grpc

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
	basev1 "github.com/lamquangmanh/protobuf/gen/go/proto/base/v1"
	permissionv1 "github.com/lamquangmanh/protobuf/gen/go/proto/permission/v1"
	"go-api/internal/repository"
	"go-api/internal/service"
)

// PermissionHandler implements gRPC PermissionService
type PermissionHandler struct {
	permissionv1.UnimplementedPermissionServiceServer
	service *service.PermissionService
}

// NewPermissionHandler creates a new PermissionHandler
func NewPermissionHandler(svc *service.PermissionService) *PermissionHandler {
	return &PermissionHandler{service: svc}
}

// GetPermission retrieves a single permission by ID
func (h *PermissionHandler) GetPermission(ctx context.Context, req *permissionv1.GetPermissionRequest) (*permissionv1.GetPermissionResponse, error) {
	id, err := uuid.Parse(req.GetPermissionId())
	if err != nil {
		return nil, err
	}
	row, err := h.service.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &permissionv1.GetPermissionResponse{Permission: permissionRepoToProto(row)}, nil
}

// GetPermissions retrieves paginated permission list with filtering
func (h *PermissionHandler) GetPermissions(ctx context.Context, req *permissionv1.GetPermissionsRequest) (*permissionv1.GetPermissionsResponse, error) {
	page, limit := int32(1), int32(20)
	if p := req.GetPagination(); p != nil {
		if p.GetPage() > 0 {
			page = p.GetPage()
		}
		if p.GetLimit() > 0 {
			limit = p.GetLimit()
		}
	}
	offset := (page - 1) * limit
	rows, total, err := h.service.List(ctx, limit, offset, req.GetFilters(), req.GetSorts())
	if err != nil {
		return nil, err
	}
	data := make([]*permissionv1.Permission, 0, len(rows))
	for _, row := range rows {
		data = append(data, permissionRepoToProto(row))
	}
	totalPages := int32(math.Ceil(float64(total) / float64(limit)))
	return &permissionv1.GetPermissionsResponse{Data: data, Pagination: &basev1.PaginationResponse{
		Page: page, Limit: limit, TotalItems: int32(total), TotalPages: totalPages, ItemCount: int32(len(data)),
	}}, nil
}

// CreatePermission creates a new permission entry
func (h *PermissionHandler) CreatePermission(ctx context.Context, req *permissionv1.CreatePermissionRequest) (*permissionv1.CreatePermissionResponse, error) {
	data := req.GetPermission()
	roleID, err := uuid.Parse(data.GetRoleId())
	if err != nil {
		return nil, err
	}
	resourceID, err := uuid.Parse(data.GetResourceId())
	if err != nil {
		return nil, err
	}
	actionID, err := uuid.Parse(data.GetActionId())
	if err != nil {
		return nil, err
	}
	row, err := h.service.Create(ctx, roleID, resourceID, actionID, req.GetUserId())
	if err != nil {
		return nil, err
	}
	return &permissionv1.CreatePermissionResponse{Permission: permissionRepoToProto(row)}, nil
}

// UpdatePermission updates an existing permission
func (h *PermissionHandler) UpdatePermission(ctx context.Context, req *permissionv1.UpdatePermissionRequest) (*permissionv1.UpdatePermissionResponse, error) {
	data := req.GetPermission()
	id, err := uuid.Parse(data.GetPermissionId())
	if err != nil {
		return nil, err
	}
	roleID, err := uuid.Parse(data.GetRoleId())
	if err != nil {
		return nil, err
	}
	resourceID, err := uuid.Parse(data.GetResourceId())
	if err != nil {
		return nil, err
	}
	actionID, err := uuid.Parse(data.GetActionId())
	if err != nil {
		return nil, err
	}
	_, err = h.service.Update(ctx, id, roleID, resourceID, actionID, req.GetUserId())
	return &permissionv1.UpdatePermissionResponse{Success: err == nil}, err
}

// DeletePermission performs soft-delete on a permission
func (h *PermissionHandler) DeletePermission(ctx context.Context, req *permissionv1.DeletePermissionRequest) (*permissionv1.DeletePermissionResponse, error) {
	id, err := uuid.Parse(req.GetPermissionId())
	if err != nil {
		return nil, err
	}
	err = h.service.Delete(ctx, id, req.GetUserId())
	return &permissionv1.DeletePermissionResponse{Success: err == nil}, err
}

// GetPermissionsByUserId retrieves all permissions for a given user
func (h *PermissionHandler) GetPermissionsByUserId(ctx context.Context, req *permissionv1.GetPermissionsByUserIdRequest) (*permissionv1.GetPermissionsByUserIdResponse, error) {
	id, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, err
	}
	rows, err := h.service.EffectiveByUser(ctx, id)
	if err != nil {
		return nil, err
	}
	permissions := make([]*permissionv1.PermissionInfo, 0, len(rows))
	for _, row := range rows {
		requestType := "VIEW"
		switch row.RequestType {
		case "HTTP":
			requestType = "HTTP"
		case "GRAPHQL":
			requestType = "GRAPHQL"
		case "GRPC":
			requestType = "GRPC"
		case "WEBSOCKET":
			requestType = "WEBSOCKET"
		}
		permissions = append(permissions, &permissionv1.PermissionInfo{
			Name: row.Name, RequestType: requestType, Method: row.Method, Url: row.Url,
		})
	}
	return &permissionv1.GetPermissionsByUserIdResponse{Permissions: permissions}, nil
}

func permissionRepoToProto(row *repository.Permission) *permissionv1.Permission {
	createdAt, updatedAt, deletedAt := "", "", ""
	if row.CreatedAt.Valid {
		createdAt = row.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.UpdatedAt.Valid {
		updatedAt = row.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.DeletedAt.Valid {
		deletedAt = row.DeletedAt.Time.UTC().Format(time.RFC3339)
	}
	createdUser, updatedUser, deletedUser := "", "", ""
	if row.CreatedUserID.Valid {
		createdUser = row.CreatedUserID.String
	}
	if row.UpdatedUserID.Valid {
		updatedUser = row.UpdatedUserID.String
	}
	if row.DeletedUserID.Valid {
		deletedUser = row.DeletedUserID.String
	}
	return &permissionv1.Permission{
		PermissionId: row.PermissionID.String(), RoleId: row.RoleID.String(), ResourceId: row.ResourceID.String(),
		ActionId: row.ActionID.String(), CreatedAt: createdAt, CreatedUserId: createdUser,
		UpdatedAt: updatedAt, UpdatedUserId: updatedUser, DeletedAt: deletedAt, DeletedUserId: deletedUser,
	}
}

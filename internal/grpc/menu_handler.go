package grpc

import (
	"context"

	"github.com/google/uuid"
	menuv1 "github.com/lamquangmanh/protobuf/gen/go/proto/menu/v1"
	"go-api/internal/repository"
	"go-api/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// MenuHandler implements gRPC MenuService
type MenuHandler struct {
	menuv1.UnimplementedMenuServiceServer
	service *service.MenuService
}

// NewMenuHandler creates a new MenuHandler
func NewMenuHandler(svc *service.MenuService) *MenuHandler {
	return &MenuHandler{service: svc}
}

// GetSuperMenus retrieves menu structure for a user
func (h *MenuHandler) GetSuperMenus(ctx context.Context, req *menuv1.GetSuperMenusRequest) (*menuv1.GetSuperMenusResponse, error) {
	nodes, err := h.service.GetSuperMenus(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	result := make([]*menuv1.SuperMenu, 0, len(nodes))
	for _, root := range nodes {
		menus := make([]*menuv1.Menu, 0, len(root.Children))
		for _, child := range root.Children {
			subMenus := make([]*menuv1.SubMenu, 0, len(child.Children))
			for _, grandchild := range child.Children {
				subMenus = append(subMenus, &menuv1.SubMenu{Name: grandchild.Name, Url: grandchild.URL})
			}
			menus = append(menus, &menuv1.Menu{Name: child.Name, Url: child.URL, Icon: &child.Icon, SubMenus: subMenus})
		}
		result = append(result, &menuv1.SuperMenu{Name: root.Name, Description: root.Description, Icon: &root.Icon, Url: root.URL, Menus: menus})
	}
	tree := make([]*menuv1.MenuTreeNode, 0, len(nodes))
	for _, node := range nodes {
		tree = append(tree, menuNodeToProto(node))
	}
	return &menuv1.GetSuperMenusResponse{SuperMenus: result, Tree: tree}, nil
}

func menuNodeToProto(node service.MenuNode) *menuv1.MenuTreeNode {
	children := make([]*menuv1.MenuTreeNode, 0, len(node.Children))
	for _, child := range node.Children {
		children = append(children, menuNodeToProto(child))
	}
	return &menuv1.MenuTreeNode{Id: node.ID, Name: node.Name, Url: node.URL, Icon: node.Icon, Children: children}
}

func menuRowToProto(id uuid.UUID, parent, resource [16]byte, parentValid, resourceValid bool, name, description, icon string, order int32, active bool) *menuv1.MenuItemData {
	item := &menuv1.MenuItemData{Id: id.String(), Name: name, Description: &description, Icon: icon, Order: order, Active: active}
	if parentValid {
		item.ParentId = uuid.UUID(parent).String()
	}
	if resourceValid {
		item.ResourceId = uuid.UUID(resource).String()
	}
	return item
}

func menuItemToProto(item *repository.MenuItem) *menuv1.MenuItemData {
	return menuRowToProto(item.MenuItemID, item.ParentID.Bytes, item.ResourceID.Bytes, item.ParentID.Valid, item.ResourceID.Valid, item.Name, item.Description, item.Icon.String, item.MenuOrder, item.Active)
}

func menuInput(item *menuv1.MenuItemData, actor string) service.MenuItemInput {
	return service.MenuItemInput{ID: item.GetId(), ParentID: item.GetParentId(), Name: item.GetName(), Description: item.Description, Icon: item.GetIcon(), ResourceID: item.GetResourceId(), Order: item.GetOrder(), Active: item.GetActive(), Actor: actor}
}

func (h *MenuHandler) ListMenuItems(ctx context.Context, _ *menuv1.ListMenuItemsRequest) (*menuv1.ListMenuItemsResponse, error) {
	rows, err := h.service.ListMenuItems(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]*menuv1.MenuItemData, 0, len(rows))
	for _, row := range rows {
		items = append(items, menuRowToProto(row.MenuItemID, row.ParentID.Bytes, row.ResourceID.Bytes, row.ParentID.Valid, row.ResourceID.Valid, row.Name, row.Description, row.Icon.String, row.MenuOrder, row.Active))
	}
	return &menuv1.ListMenuItemsResponse{Items: items}, nil
}

func (h *MenuHandler) CreateMenuItem(ctx context.Context, req *menuv1.CreateMenuItemRequest) (*menuv1.MenuItemResponse, error) {
	if req.GetItem() == nil {
		return nil, status.Error(codes.InvalidArgument, "menu item is required")
	}
	item, err := h.service.SaveMenuItem(ctx, menuInput(req.GetItem(), req.GetUserId()), false)
	if err != nil {
		return nil, err
	}
	return &menuv1.MenuItemResponse{Item: menuItemToProto(item)}, nil
}

func (h *MenuHandler) UpdateMenuItem(ctx context.Context, req *menuv1.UpdateMenuItemRequest) (*menuv1.MenuItemResponse, error) {
	if req.GetItem() == nil {
		return nil, status.Error(codes.InvalidArgument, "menu item is required")
	}
	item, err := h.service.SaveMenuItem(ctx, menuInput(req.GetItem(), req.GetUserId()), true)
	if err != nil {
		return nil, err
	}
	return &menuv1.MenuItemResponse{Item: menuItemToProto(item)}, nil
}

func (h *MenuHandler) DeleteMenuItem(ctx context.Context, req *menuv1.DeleteMenuItemRequest) (*menuv1.DeleteMenuItemResponse, error) {
	if err := h.service.DeleteMenuItem(ctx, req.GetId(), req.GetUserId()); err != nil {
		return nil, err
	}
	return &menuv1.DeleteMenuItemResponse{Success: true}, nil
}

func (h *MenuHandler) ReorderMenuItems(ctx context.Context, req *menuv1.ReorderMenuItemsRequest) (*menuv1.ReorderMenuItemsResponse, error) {
	if err := h.service.ReorderMenuItems(ctx, req.GetParentId(), req.GetMenuIds(), req.GetUserId()); err != nil {
		return nil, err
	}
	return &menuv1.ReorderMenuItemsResponse{Success: true}, nil
}

func (h *MenuHandler) GetResourceDefaultView(ctx context.Context, req *menuv1.GetResourceDefaultViewRequest) (*menuv1.ResourceDefaultViewResponse, error) {
	id, err := h.service.GetDefaultView(ctx, req.GetResourceId())
	if err != nil {
		return nil, err
	}
	return &menuv1.ResourceDefaultViewResponse{ActionId: id}, nil
}

func (h *MenuHandler) SetResourceDefaultView(ctx context.Context, req *menuv1.SetResourceDefaultViewRequest) (*menuv1.ResourceDefaultViewResponse, error) {
	if err := h.service.SetDefaultView(ctx, req.GetResourceId(), req.GetActionId(), req.GetUserId()); err != nil {
		return nil, err
	}
	return &menuv1.ResourceDefaultViewResponse{ActionId: req.GetActionId()}, nil
}

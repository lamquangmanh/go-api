package grpc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go-api/internal/repository"
	"go-api/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	actionv1 "github.com/lamquangmanh/protobuf/gen/go/proto/action/v1"
	basev1 "github.com/lamquangmanh/protobuf/gen/go/proto/base/v1"
	modulev1 "github.com/lamquangmanh/protobuf/gen/go/proto/module/v1"
	productv1 "github.com/lamquangmanh/protobuf/gen/go/proto/product/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type responseTestDB struct {
	queryErr error
	rowErr   error
}

func (db responseTestDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	panic("unexpected Exec")
}

func (db responseTestDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	if db.queryErr != nil {
		return nil, db.queryErr
	}
	return emptyResponseRows{}, nil
}

func (db responseTestDB) QueryRow(_ context.Context, sql string, _ ...interface{}) pgx.Row {
	// Module update first validates its product with a separate SELECT.
	if strings.Contains(sql, "-- name: GetProduct :one") {
		return responseTestRow{}
	}
	return responseTestRow{err: db.rowErr}
}

type responseTestRow struct{ err error }

func (r responseTestRow) Scan(...interface{}) error { return r.err }

type emptyResponseRows struct{ pgx.Rows }

func (emptyResponseRows) Close()     {}
func (emptyResponseRows) Next() bool { return false }
func (emptyResponseRows) Err() error { return nil }

const responseTestID = "7f8e4d72-00bb-4f4c-a842-8b302f022a90"

func TestActionAndModuleMutationResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*repository.Queries) (bool, error)
	}{
		{"update action", func(q *repository.Queries) (bool, error) {
			h := NewActionHandler(service.NewActionService(q))
			response, err := h.UpdateAction(context.Background(), &actionv1.UpdateActionRequest{
				Action: &actionv1.UpdateActionData{ActionId: responseTestID, ResourceId: responseTestID, Name: "read"},
			})
			return response.GetSuccess(), err
		}},
		{"delete action", func(q *repository.Queries) (bool, error) {
			h := NewActionHandler(service.NewActionService(q))
			response, err := h.DeleteAction(context.Background(), &actionv1.DeleteActionRequest{ActionId: responseTestID})
			return response.GetSuccess(), err
		}},
		{"update module", func(q *repository.Queries) (bool, error) {
			h := NewModuleHandler(service.NewModuleService(q), service.NewProductService(q))
			response, err := h.UpdateModule(context.Background(), &modulev1.UpdateModuleRequest{
				Module: &modulev1.UpdateModuleData{ModuleId: responseTestID, ProductId: responseTestID, Name: "module"},
			})
			return response.GetSuccess(), err
		}},
		{"delete module", func(q *repository.Queries) (bool, error) {
			h := NewModuleHandler(service.NewModuleService(q), service.NewProductService(q))
			response, err := h.DeleteModule(context.Background(), &modulev1.DeleteModuleRequest{ModuleId: responseTestID})
			return response.GetSuccess(), err
		}},
	} {
		t.Run(tc.name+"/success", func(t *testing.T) {
			success, err := tc.call(repository.New(responseTestDB{}))
			if err != nil || !success {
				t.Fatalf("success = %v, error = %v", success, err)
			}
		})
		t.Run(tc.name+"/not-found", func(t *testing.T) {
			success, err := tc.call(repository.New(responseTestDB{rowErr: pgx.ErrNoRows}))
			if err == nil || success {
				t.Fatalf("success = %v, error = %v; want error and no success", success, err)
			}
		})
	}
}

func TestListResponsesAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*repository.Queries, []*basev1.Sort) (int, int32, error)
	}{
		{"actions", func(q *repository.Queries, sorts []*basev1.Sort) (int, int32, error) {
			h := NewActionHandler(service.NewActionService(q))
			r, err := h.GetActions(context.Background(), &actionv1.GetActionsRequest{Sorts: sorts})
			return len(r.GetData()), r.GetPagination().GetLimit(), err
		}},
		{"modules", func(q *repository.Queries, sorts []*basev1.Sort) (int, int32, error) {
			h := NewModuleHandler(service.NewModuleService(q), service.NewProductService(q))
			r, err := h.GetModules(context.Background(), &modulev1.GetModulesRequest{Sorts: sorts})
			return len(r.GetData()), r.GetPagination().GetLimit(), err
		}},
		{"products", func(q *repository.Queries, sorts []*basev1.Sort) (int, int32, error) {
			h := NewProductHandler(service.NewProductService(q))
			r, err := h.GetProducts(context.Background(), &productv1.GetProductsRequest{Sorts: sorts})
			return len(r.GetData()), r.GetPagination().GetLimit(), err
		}},
	} {
		t.Run(tc.name+"/empty success", func(t *testing.T) {
			count, limit, err := tc.call(repository.New(responseTestDB{}), nil)
			if err != nil || count != 0 || limit != 20 {
				t.Fatalf("count = %d, limit = %d, error = %v", count, limit, err)
			}
		})
		t.Run(tc.name+"/invalid sort", func(t *testing.T) {
			_, _, err := tc.call(repository.New(responseTestDB{}), []*basev1.Sort{{Field: "not_a_field"}})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("error = %v; want InvalidArgument", err)
			}
		})
		t.Run(tc.name+"/database error", func(t *testing.T) {
			_, _, err := tc.call(repository.New(responseTestDB{queryErr: errors.New("database unavailable")}), nil)
			if status.Code(err) != codes.Internal || !strings.Contains(err.Error(), "database unavailable") {
				t.Fatalf("error = %v; want Internal with database error", err)
			}
		})
		t.Run(tc.name+"/count error", func(t *testing.T) {
			_, _, err := tc.call(repository.New(responseTestDB{rowErr: errors.New("count unavailable")}), nil)
			if status.Code(err) != codes.Internal || !strings.Contains(err.Error(), "count unavailable") {
				t.Fatalf("error = %v; want Internal with count error", err)
			}
		})
	}
}

func TestListInvalidFilterReturnsErrorWithoutResponse(t *testing.T) {
	q := repository.New(responseTestDB{})
	filter := []*basev1.Filter{{Field: "not_a_field"}}
	for _, tc := range []struct {
		name string
		call func() (bool, error)
	}{
		{"actions", func() (bool, error) {
			r, err := NewActionHandler(service.NewActionService(q)).GetActions(context.Background(), &actionv1.GetActionsRequest{Filters: filter})
			return r != nil, err
		}},
		{"modules", func() (bool, error) {
			r, err := NewModuleHandler(service.NewModuleService(q), service.NewProductService(q)).GetModules(context.Background(), &modulev1.GetModulesRequest{Filters: filter})
			return r != nil, err
		}},
		{"products", func() (bool, error) {
			r, err := NewProductHandler(service.NewProductService(q)).GetProducts(context.Background(), &productv1.GetProductsRequest{Filters: filter})
			return r != nil, err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hasResponse, err := tc.call()
			if hasResponse || status.Code(err) != codes.InvalidArgument {
				t.Fatalf("has response = %v, error = %v; want nil response and InvalidArgument", hasResponse, err)
			}
		})
	}
}

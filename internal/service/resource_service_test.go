package service

import (
	"testing"

	"github.com/google/uuid"
	"go-api/internal/repository"
)

func TestReconcileResourceActionsPreservesIdentitiesAndRemovesOmittedActions(t *testing.T) {
	kept, removed := uuid.New(), uuid.New()
	old := []*repository.Action{{ActionID: kept}, {ActionID: removed}}
	input := []ResourceActionInput{
		{ID: kept.String(), Name: "Renamed", URL: "/new"},
		{Name: "New"},
	}

	updates, creates, deletes, errs := reconcileResourceActions(old, input)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(updates) != 1 || updates[0].id != kept || updates[0].action.URL != "/new" {
		t.Fatalf("existing action not preserved: %+v", updates)
	}
	if len(creates) != 1 || creates[0].Name != "New" {
		t.Fatalf("new action not created: %+v", creates)
	}
	if len(deletes) != 1 || deletes[0] != removed {
		t.Fatalf("omitted action not deleted: %+v", deletes)
	}
}

func TestReconcileResourceActionsRejectsInvalidIdentities(t *testing.T) {
	id := uuid.New()
	old := []*repository.Action{{ActionID: id}}
	tests := map[string][]ResourceActionInput{
		"malformed":  {{ID: "bad", Name: "View"}},
		"foreign":    {{ID: uuid.NewString(), Name: "View"}},
		"duplicate":  {{ID: id.String(), Name: "View"}, {ID: id.String(), Name: "View"}},
		"empty name": {{ID: id.String(), Name: " "}},
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, _, errs := reconcileResourceActions(old, input)
			if len(errs) == 0 {
				t.Fatal("expected invalid input to be rejected")
			}
		})
	}
}

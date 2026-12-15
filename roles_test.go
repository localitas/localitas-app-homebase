package homebase

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	client "github.com/localitas/localitas-go"
)

// The app asks for the role that opens its device plugins to it.
func TestRolesJSON_AsksForItsPlugins(t *testing.T) {
	w := httptest.NewRecorder()
	HandleRoles(w, httptest.NewRequest("GET", "/roles.json", nil))
	var spec client.RoleSpec
	if err := json.NewDecoder(w.Body).Decode(&spec); err != nil || len(spec.Roles) != 1 {
		t.Fatalf("roles.json: %v, %+v", err, spec)
	}
	if role := spec.Roles[0]; !slices.Contains(role.Opens, "app:homebase-*") || role.Level != client.ScopeAdmin {
		t.Fatalf("homebase asks for %+v, want its plugins opened at admin", role)
	}
}

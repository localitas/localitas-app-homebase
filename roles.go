package homebase

import (
	"net/http"

	client "github.com/localitas/localitas-go"
)

// roleSpec is what the app asks the cluster's admin for, its roles.json:
// it finds its device plugins (the apps named homebase-*) and drives them,
// configuring them too.
var roleSpec = client.RoleSpec{Roles: []client.RoleRequest{{
	Name:        "plugins",
	Description: "Finds the device plugins (apps named homebase-*), reads their devices, sends them commands and configures them",
	Level:       client.ScopeAdmin,
	Opens:       []string{"app:homebase-*"},
}}}

func HandleRoles(w http.ResponseWriter, r *http.Request) {
	roleSpec.ServeHTTP(w, r)
}

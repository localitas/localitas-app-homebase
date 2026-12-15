package homebase

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Homebase reaches the Matter sidecar through core, with its own token:
// core reaches the sidecar wherever it runs and tells it homebase calls, at
// the level homebase's role gives. The sidecar no longer shares a token
// with homebase, which an app's own token, not the node's, could not match.
func TestMatterThroughCore_HomebaseReachesTheSidecarThroughCore(t *testing.T) {
	type seen struct{ path, bearer string }
	calls := make(chan seen, 1)
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- seen{r.URL.Path, r.Header.Get("Authorization")}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	defer core.Close()
	sidecar := NewSidecarClient(MatterThroughCore(core.URL + "/"))
	sidecar.SetToken("lt_homebases_own")
	if _, err := sidecar.ListDevices(); err != nil {
		t.Fatal(err)
	}
	got := <-calls
	if got.path != "/apps/ext/homebase-matter/devices" || got.bearer != "Bearer lt_homebases_own" {
		t.Fatalf("homebase reached the sidecar at %s with %q, want through core with its own token", got.path, got.bearer)
	}
}

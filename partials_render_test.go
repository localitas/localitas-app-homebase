package homebase

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeviceDetailRenders(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPartial(rec, "templates/partials/_device_detail.html", "device_detail", deviceDetailData{Device: &Device{
		ID: "dev-1", Name: "Desk Lamp", DeviceType: "dimmable_light", Room: "Office",
		Vendor: "Acme", Model: "L1", Clusters: []string{"OnOff", "LevelControl"}, Online: true,
	}})
	body := rec.Body.String()
	for _, want := range []string{"Desk Lamp", "dev-1", "Office", "Acme", "L1", "LevelControl", "dimmable_light"} {
		if !strings.Contains(body, want) {
			t.Errorf("device detail lacks %q", want)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</div>") {
		t.Errorf("device detail did not render to its end:\n%s", body)
	}
}

func TestPluginSettingsRenders(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPartial(rec, "templates/partials/_plugin_settings.html", "plugin_settings", pluginSettingsData{
		Plugins: []PluginInfo{
			{Name: "ring", DisplayName: "Ring", URL: "http://127.0.0.1:9000"},
			{Name: "hue", DisplayName: "Hue", URL: "http://127.0.0.1:9001"},
		},
		Credentials: map[string]string{"ring": "vault-ring-1"},
	})
	body := rec.Body.String()
	for _, want := range []string{"Ring", "http://127.0.0.1:9000", `value="vault-ring-1"`, `hx-delete="partials/plugin-credential/ring"`, "Hue"} {
		if !strings.Contains(body, want) {
			t.Errorf("plugin settings lack %q", want)
		}
	}
	if strings.Contains(body, `hx-delete="partials/plugin-credential/hue"`) {
		t.Error("a plugin without a credential offers to delete one")
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</div>") {
		t.Errorf("plugin settings did not render to the end:\n%s", body)
	}
}

// The plugin settings show each plugin's saved credential; when the saved
// credentials cannot be read, the page says so instead of showing every
// plugin without one, which invited setting them again.
func TestPluginSettings_ShowsSavedCredentialsOrFails(t *testing.T) {
	db := migratedDB(t)
	store := NewStore(db)
	if err := store.SetPluginCredential(context.Background(), "ring", "vault-ring-1"); err != nil {
		t.Fatal(err)
	}
	p := &partialHandler{app: &App{BasePath: "/", Store: store}}

	rec := httptest.NewRecorder()
	p.handlePluginSettings(rec, httptest.NewRequest("GET", "/partials/plugin-settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("plugin settings: %d %s", rec.Code, rec.Body.String())
	}

	db.Close()
	rec = httptest.NewRecorder()
	p.handlePluginSettings(rec, httptest.NewRequest("GET", "/partials/plugin-settings", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "failed to read plugin credentials") {
		t.Fatalf("with credentials that cannot be read: %d %s, want 500", rec.Code, rec.Body.String())
	}
}

func TestPluginSettingsRenders_NoPlugins(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPartial(rec, "templates/partials/_plugin_settings.html", "plugin_settings", pluginSettingsData{})
	if !strings.Contains(rec.Body.String(), "No plugins discovered yet.") {
		t.Errorf("empty plugin settings:\n%s", rec.Body.String())
	}
}

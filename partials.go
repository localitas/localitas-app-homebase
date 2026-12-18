package homebase

import (
	"fmt"
	"html/template"
	"net/http"
)

type partialHandler struct {
	app *App
}

type roomGroup struct {
	Name    string
	Devices []*Device
}

type sidebarData struct {
	Rooms      []roomGroup
	SelectedID string
}

func (p *partialHandler) handleSidebar(w http.ResponseWriter, r *http.Request) {
	devices, err := p.app.Store.ListDevices(r.Context())
	if err != nil {
		http.Error(w, "failed to list devices", http.StatusInternalServerError)
		return
	}

	data := sidebarData{
		Rooms:      groupByRoom(devices),
		SelectedID: r.URL.Query().Get("id"),
	}
	renderPartial(w, "templates/partials/_sidebar_list.html", "sidebar_list", data)
}

func (p *partialHandler) handleEmpty(w http.ResponseWriter, r *http.Request) {
	renderPartial(w, "templates/partials/_empty.html", "empty", nil)
}

func (p *partialHandler) handleDeviceDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dev, err := p.app.Store.GetDevice(r.Context(), id)
	if err != nil {
		p.handleEmpty(w, r)
		return
	}
	renderPartial(w, "templates/partials/_device_detail.html", "device_detail", deviceDetailData{Device: dev})
}

// deviceDetailData is _device_detail.html's data.
type deviceDetailData struct {
	Device *Device
}

// pluginSettingsData is _plugin_settings.html's data: the plugins found and
// each one's vault credential public ID by plugin name.
type pluginSettingsData struct {
	Plugins     []PluginInfo
	Credentials map[string]string
}

func (p *partialHandler) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := r.FormValue("name")
	room := r.FormValue("room")

	if err := p.app.Store.UpdateDevice(r.Context(), id, DeviceUpdate{Name: name, Room: room}); err != nil {
		http.Error(w, "failed to update device", http.StatusInternalServerError)
		return
	}

	p.handleDeviceDetail(w, r)
}

func (p *partialHandler) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dev, err := p.app.Store.GetDevice(r.Context(), id)
	if err != nil {
		http.Error(w, "device not found", http.StatusNotFound)
		return
	}

	if !dev.Virtual {
		if err := p.app.Sidecar.Decommission(dev.NodeID); err != nil {
			logger.Warn("decommission warning", "device_id", id, "error", err)
		}
	}

	if p.app.HAP != nil {
		p.app.HAP.RemoveDevice(id)
	}

	if err := p.app.Store.DeleteDevice(r.Context(), id); err != nil {
		http.Error(w, "failed to delete device", http.StatusInternalServerError)
		return
	}

	p.handleEmpty(w, r)
}

func (p *partialHandler) handleAddForm(w http.ResponseWriter, r *http.Request) {
	renderPartial(w, "templates/partials/_add_form.html", "add_form", nil)
}

func (p *partialHandler) handleCommission(w http.ResponseWriter, r *http.Request) {
	setupCode := r.FormValue("setup_code")
	name := r.FormValue("name")
	room := r.FormValue("room")

	if setupCode == "" || name == "" {
		http.Error(w, "setup_code and name required", http.StatusBadRequest)
		return
	}

	result, err := p.app.Sidecar.Commission(setupCode)
	if err != nil {
		http.Error(w, "commissioning failed: "+err.Error(), http.StatusBadGateway)
		return
	}

	deviceType := DeviceTypeFromClusters(result.Clusters)

	dev, err := p.app.Store.CreateDevice(
		r.Context(),
		result.NodeID,
		name,
		deviceType,
		room,
		result.Vendor,
		result.Model,
		result.Clusters,
		false,
	)
	if err != nil {
		http.Error(w, "failed to save device: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if p.app.HAP != nil {
		if err := p.app.HAP.AddDevice(dev); err != nil {
			logger.Warn("HAP add device failed", "error", err)
		}
	}

	renderPartialWithOOB(w, "templates/partials/_device_detail.html", "device_detail", deviceDetailData{Device: dev}, p, r)
}

func (p *partialHandler) handleCreateVirtual(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	deviceType := r.FormValue("device_type")
	room := r.FormValue("room")

	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if deviceType == "" {
		deviceType = "switch"
	}

	clusters := clustersForDeviceType(deviceType)

	nodeID, err := p.app.Store.NextVirtualNodeID(r.Context())
	if err != nil {
		http.Error(w, "failed to allocate node ID", http.StatusInternalServerError)
		return
	}

	dev, err := p.app.Store.CreateDevice(
		r.Context(),
		nodeID,
		name,
		deviceType,
		room,
		"Homebase",
		"Virtual "+deviceType,
		clusters,
		true,
	)
	if err != nil {
		http.Error(w, "failed to create device: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if p.app.HAP != nil {
		if err := p.app.HAP.AddDevice(dev); err != nil {
			logger.Warn("HAP add virtual device failed", "error", err)
		}
	}

	renderPartialWithOOB(w, "templates/partials/_device_detail.html", "device_detail", deviceDetailData{Device: dev}, p, r)
}

func (p *partialHandler) handlePluginSettings(w http.ResponseWriter, r *http.Request) {
	var plugins []PluginInfo
	if p.app.Plugins != nil {
		plugins = p.app.Plugins.ListPlugins(r.Context())
	}

	// Settings shown without their credentials would read as none set,
	// and invite setting them again.
	credentials := make(map[string]string)
	creds, err := p.app.Store.ListPluginCredentials(r.Context())
	if err != nil {
		logger.Error("plugin credentials not read", "error", err)
		http.Error(w, "failed to read plugin credentials", http.StatusInternalServerError)
		return
	}
	for _, c := range creds {
		credentials[c.PluginName] = c.VaultPublicID
	}

	renderPartial(w, "templates/partials/_plugin_settings.html", "plugin_settings", pluginSettingsData{
		Plugins:     plugins,
		Credentials: credentials,
	})
}

func (p *partialHandler) handleSetPluginCredential(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	vaultID := r.FormValue("vault_public_id")

	if vaultID == "" {
		http.Error(w, "vault_public_id is required", http.StatusBadRequest)
		return
	}

	if err := p.app.Store.SetPluginCredential(r.Context(), name, vaultID); err != nil {
		http.Error(w, "failed to save credential", http.StatusInternalServerError)
		return
	}

	if p.app.Plugins != nil {
		plugin := p.app.Plugins.GetPlugin(name)
		if plugin != nil {
			p.app.Plugins.ConfigurePlugin(r.Context(), plugin)
		}
	}

	p.handlePluginSettings(w, r)
}

func (p *partialHandler) handleDeletePluginCredential(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p.app.Store.DeletePluginCredential(r.Context(), name)
	p.handlePluginSettings(w, r)
}

func (p *partialHandler) handleSidecarStatus(w http.ResponseWriter, r *http.Request) {
	healthy := p.app.Sidecar.Healthy()
	data := map[string]bool{"Healthy": healthy}
	renderPartial(w, "templates/partials/_sidecar_status.html", "sidecar_status", data)
}

func renderPartial(w http.ResponseWriter, file, name string, data interface{}) {
	content, err := TemplatesFS.ReadFile(file)
	if err != nil {
		logger.Error("partial read error", "file", file, "error", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	tmpl, err := template.New(name).Parse(string(content))
	if err != nil {
		logger.Error("partial parse error", "file", file, "error", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		logger.Error("partial render error", "file", file, "error", err)
	}
}

func renderPartialWithOOB(w http.ResponseWriter, file, name string, data interface{}, p *partialHandler, r *http.Request) {
	content, err := TemplatesFS.ReadFile(file)
	if err != nil {
		logger.Error("partial read error", "file", file, "error", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	tmpl, err := template.New(name).Parse(string(content))
	if err != nil {
		logger.Error("partial parse error", "file", file, "error", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		logger.Error("partial render error", "file", file, "error", err)
	}

	devices, err := p.app.Store.ListDevices(r.Context())
	if err != nil {
		return
	}
	sidebarContent, err := TemplatesFS.ReadFile("templates/partials/_sidebar_list.html")
	if err != nil {
		return
	}
	sidebarTmpl, err := template.New("sidebar_list").Parse(string(sidebarContent))
	if err != nil {
		return
	}
	fmt.Fprint(w, `<div id="homebase-sidebar-list" hx-swap-oob="true">`)
	sidebarData := sidebarData{Rooms: groupByRoom(devices)}
	sidebarTmpl.ExecuteTemplate(w, "sidebar_list", sidebarData)
	fmt.Fprint(w, `</div>`)
}

func groupByRoom(devices []*Device) []roomGroup {
	grouped := make(map[string][]*Device)
	var roomOrder []string
	seen := make(map[string]bool)
	for _, d := range devices {
		room := d.Room
		if !seen[room] {
			seen[room] = true
			roomOrder = append(roomOrder, room)
		}
		grouped[room] = append(grouped[room], d)
	}

	var rooms []roomGroup
	for _, name := range roomOrder {
		rooms = append(rooms, roomGroup{Name: name, Devices: grouped[name]})
	}
	return rooms
}

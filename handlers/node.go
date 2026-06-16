package handlers

import (
	"net/http"

	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/models"
)

type NodeHandler struct {
	nm  *models.NodeManager
	cfg *config.Config
}

func NewNodeHandler(nm *models.NodeManager, cfg *config.Config) *NodeHandler {
	return &NodeHandler{nm: nm, cfg: cfg}
}

func (h *NodeHandler) Index(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.nm.ActiveNodes()
	if err != nil {
		http.Error(w, "Failed to load nodes", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Nodes": nodes,
	}
	renderTemplate(w, "node_index", data)
}

func (h *NodeHandler) Create(w http.ResponseWriter, r *http.Request) {
	uuid := r.FormValue("uuid")
	ip := r.RemoteAddr
	userAgent := r.UserAgent()

	node, err := h.nm.FindOrCreate(uuid, ip, userAgent)
	if err != nil {
		http.Error(w, "Failed to create node", http.StatusInternalServerError)
		return
	}

	renderJSON(w, node)
}

func (h *NodeHandler) BotJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")

	data := map[string]interface{}{
		"HTTPBase": h.cfg.NodeHTTPBase,
		"WSBase":   h.cfg.NodeWSBase,
	}
	renderRawTemplate(w, "botjs.html", data)
}

func (h *NodeHandler) NodeHTML(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"HTTPBase": h.cfg.NodeHTTPBase,
	}
	renderTemplate(w, "node", data)
}

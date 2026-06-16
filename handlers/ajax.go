package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/models"
)

type AjaxHandler struct {
	nm  *models.NodeManager
	bm  *models.BlockManager
	cfg *config.Config
}

func NewAjaxHandler(nm *models.NodeManager, bm *models.BlockManager, cfg *config.Config) *AjaxHandler {
	return &AjaxHandler{nm: nm, bm: bm, cfg: cfg}
}

func (h *AjaxHandler) Register(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("uuid")

	if err == nil && cookie != nil && cookie.Value != "" {
		node, findErr := h.nm.FindByUUID(cookie.Value)
		if findErr != nil {
			http.Error(w, fmt.Sprintf("Invalid UUID %s.", cookie.Value), http.StatusInternalServerError)
			return
		}
		h.nm.Touch(node.UUID)
		w.WriteHeader(http.StatusOK)
		return
	}

	newUUID := uuid.New().String()
	node, err := h.nm.CreateNode(newUUID, r.RemoteAddr, r.UserAgent())
	if err != nil {
		log.Printf("create node error: %v", err)
		http.Error(w, "Failed to create node", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:  "uuid",
		Value: node.UUID,
		Path:  "/",
	})
	w.WriteHeader(http.StatusOK)
}

func (h *AjaxHandler) BlockUpload(w http.ResponseWriter, r *http.Request) {
	blockID := r.FormValue("block_id")
	blockData := r.FormValue("block_data")

	if blockID == "" || blockData == "" {
		http.Error(w, "missing block_id or block_data", http.StatusBadRequest)
		return
	}

	if err := h.bm.StoreBlockData(blockID, blockData); err != nil {
		log.Printf("store block data error: %v", err)
		http.Error(w, "failed to store block", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *AjaxHandler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("uuid")
	if err != nil {
		http.Error(w, "no uuid cookie", http.StatusUnauthorized)
		return
	}

	node, err := h.nm.FindByUUID(cookie.Value)
	if err != nil {
		http.Error(w, "invalid uuid", http.StatusUnauthorized)
		return
	}

	h.nm.Touch(node.UUID)

	toDelete := []string{}

	var req struct {
		Blocks []struct {
			BlockID string `json:"block_id"`
			MD5     string `json:"md5"`
		} `json:"blocks"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
		for _, block := range req.Blocks {
			if !h.bm.ValidateBlockNode(block.BlockID, node.UUID) {
				toDelete = append(toDelete, block.BlockID)
			} else if block.MD5 == h.bm.GetBlockMD5(block.BlockID) {
				h.bm.TouchBlockNode(block.BlockID, node.UUID)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"to_delete": toDelete,
	})
}

func (h *AjaxHandler) CheckQueue(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("uuid")
	if err != nil {
		http.Error(w, "no uuid cookie", http.StatusUnauthorized)
		return
	}

	node, err := h.nm.FindByUUID(cookie.Value)
	if err != nil {
		http.Error(w, "invalid uuid", http.StatusUnauthorized)
		return
	}

	h.nm.Touch(node.UUID)

	toSend, toStore, err := h.bm.GetQueueCommands(node.UUID)
	if err != nil {
		log.Printf("queue error: %v", err)
		http.Error(w, "queue error", http.StatusInternalServerError)
		return
	}

	type storeItem struct {
		BlockID   string `json:"block_id"`
		BlockData string `json:"block_data"`
	}

	sendList := []string{}
	storeList := []storeItem{}

	if toSend != nil {
		sendList = toSend
	}
	if toStore != nil {
		for _, s := range toStore {
			data, err := h.bm.GetBlockDataSimple(s.BlockKey)
			blockData := s.BlockData
			if blockData == "" && err == nil {
				blockData = data
			}
			storeList = append(storeList, storeItem{
				BlockID:   s.BlockKey,
				BlockData: blockData,
			})
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"to_send":  sendList,
		"to_store": storeList,
	})
}

func (h *AjaxHandler) HeartbeatLegacy(w http.ResponseWriter, r *http.Request) {
	_ = time.Now()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"to_delete": []string{},
	})
}

package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/models"
)

type FileHandler struct {
	fm  *models.FileManager
	nm  *models.NodeManager
	bm  *models.BlockManager
	cfg *config.Config
}

func NewFileHandler(fm *models.FileManager, nm *models.NodeManager, bm *models.BlockManager, cfg *config.Config) *FileHandler {
	return &FileHandler{fm: fm, nm: nm, bm: bm, cfg: cfg}
}

func (h *FileHandler) Index(w http.ResponseWriter, r *http.Request) {
	files, err := h.fm.All()
	if err != nil {
		http.Error(w, "Failed to load files", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Files": files,
	}
	renderTemplate(w, "file_index", data)
}

func (h *FileHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		renderTemplate(w, "file_create", nil)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	password := r.FormValue("password")

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "No file provided", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data := make([]byte, header.Size)
	if _, err := file.Read(data); err != nil {
		http.Error(w, "Failed to read file", http.StatusInternalServerError)
		return
	}

	hf, err := h.fm.Create(name)
	if err != nil {
		http.Error(w, "Failed to create file record", http.StatusInternalServerError)
		return
	}

	if err := h.fm.StoreFile(hf.ID, header.Filename, header.Header.Get("Content-Type"), data, password); err != nil {
		log.Printf("store file warning: %v", err)
	}

	http.Redirect(w, r, "/file", http.StatusSeeOther)
}

func (h *FileHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	if err := h.fm.Delete(id); err != nil {
		http.Error(w, "Failed to delete file", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/file", http.StatusSeeOther)
}

func (h *FileHandler) Fetch(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	f, err := h.fm.Find(id)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	data := map[string]interface{}{
		"File": f,
	}
	renderTemplate(w, "file_fetch", data)
}

func (h *FileHandler) Detail(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	f, err := h.fm.Find(id)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	blockKeys, err := h.fm.GetBlockKeys(id)
	if err != nil {
		http.Error(w, "Failed to load blocks", http.StatusInternalServerError)
		return
	}

	type BlockDetail struct {
		Key   string
		Nodes []struct {
			NodeUUID string
			StoredAt string
		}
	}

	var details []BlockDetail
	for _, bk := range blockKeys {
		bd := BlockDetail{Key: bk}
		blockNodes, _ := h.bm.GetBlockNodes(bk, h.cfg.BlockExpiration)
		for _, bn := range blockNodes {
			bd.Nodes = append(bd.Nodes, struct {
				NodeUUID string
				StoredAt string
			}{bn.NodeUUID, bn.StoredAt.Format("2006-01-02 15:04:05 UTC")})
		}
		details = append(details, bd)
	}

	data := map[string]interface{}{
		"File":   f,
		"Blocks": details,
	}
	renderTemplate(w, "file_detail", data)
}

func (h *FileHandler) Retrieve(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	if err := h.fm.RetrieveFile(id); err != nil {
		log.Printf("retrieve error: %v", err)
		http.Error(w, "Failed to retrieve", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *FileHandler) DownloadReady(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	password := r.FormValue("password")

	fileData, err := h.fm.AssembleFile(id, password)
	if err != nil {
		if ferr, ok := err.(*models.FileNotFoundError); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"err":        "incomplete",
				"percentage": ferr.Percentage,
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"err": "password_incorrect",
		})
		return
	}

	_ = fileData
	w.WriteHeader(http.StatusOK)
}

func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid file ID", http.StatusBadRequest)
		return
	}

	password := r.FormValue("password")

	fileData, err := h.fm.AssembleFile(id, password)
	if err != nil {
		http.Error(w, "Failed to assemble file", http.StatusNotFound)
		return
	}

	decoded, err := base64.StdEncoding.DecodeString(fileData.Data)
	if err != nil {
		http.Error(w, "Failed to decode file", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileData.Filename))
	w.Header().Set("Content-Type", fileData.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(decoded)))
	w.Write(decoded)
}

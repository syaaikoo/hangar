package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/hangar-panel/hangar/internal/fsmgr"
)

const maxTextFile = 2 << 20 // 2 MiB for editor
const maxUpload = 512 << 20 // 512 MiB per upload

func (a *App) volumeManager(id string) (*fsmgr.Manager, error) {
	return fsmgr.New(a.volumeDir(id))
}

func (a *App) handleFileList(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := r.URL.Query().Get("path")
	if r.URL.Query().Get("download") == "1" {
		f, info, err := mgr.Open(p)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(info.Name())))
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		return
	}
	entries, err := mgr.List(p)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "entries": entries})
}

func (a *App) handleFileRead(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := r.URL.Query().Get("path")
	data, err := mgr.ReadAll(p, maxTextFile)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "content": string(data), "size": len(data)})
}

func (a *App) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	if len(req.Content) > maxTextFile {
		writeErr(w, http.StatusRequestEntityTooLarge, "konten terlalu besar")
		return
	}
	p := r.URL.Query().Get("path")
	if p == "" {
		writeErr(w, http.StatusBadRequest, "path wajib diisi")
		return
	}
	if err := mgr.Write(p, []byte(req.Content)); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.logActivity(r, "file.write", fmt.Sprintf("%s:%s", sv.Name, p))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(8<<20))
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "form tidak valid: "+err.Error())
		return
	}
	dir := r.URL.Query().Get("path")
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "berkas tidak ditemukan pada form")
		return
	}
	defer file.Close()
	name := filepath.Base(header.Filename)
	if name == "" || name == "." || name == "/" {
		writeErr(w, http.StatusBadRequest, "nama berkas tidak valid")
		return
	}
	target := strings.Trim(strings.Join([]string{dir, name}, "/"), "/")
	n, err := mgr.CreateFile(target, file, maxUpload)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.logActivity(r, "file.upload", fmt.Sprintf("%s:%s (%d bytes)", sv.Name, target, n))
	writeJSON(w, http.StatusCreated, map[string]any{"path": target, "size": n})
}

func (a *App) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	if req.Path == "" {
		writeErr(w, http.StatusBadRequest, "path wajib diisi")
		return
	}
	if err := mgr.Mkdir(req.Path); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleFileRename(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return
	}
	if req.From == "" || req.To == "" {
		writeErr(w, http.StatusBadRequest, "from dan to wajib diisi")
		return
	}
	if err := mgr.Rename(req.From, req.To); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.logActivity(r, "file.rename", fmt.Sprintf("%s:%s -> %s", sv.Name, req.From, req.To))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	sv := a.loadServer(w, r)
	if sv == nil {
		return
	}
	mgr, err := a.volumeManager(sv.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := r.URL.Query().Get("path")
	if p == "" {
		writeErr(w, http.StatusBadRequest, "path wajib diisi")
		return
	}
	if err := mgr.Delete(p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.logActivity(r, "file.delete", fmt.Sprintf("%s:%s", sv.Name, p))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var _ = io.Discard
var _ = json.Marshal

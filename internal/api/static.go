package api

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// serveSPA serves static assets from fsys, falling back to index.html for
// client-side routes.
func serveSPA(fsys fs.FS, w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" || p == "." {
		p = "index.html"
	}
	if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		f, err := fsys.Open(p)
		if err == nil {
			defer f.Close()
			if rs, ok := f.(io.ReadSeeker); ok {
				http.ServeContent(w, r, p, st.ModTime(), rs)
				return
			}
			http.ServeContent(w, r, p, st.ModTime(), nil)
			return
		}
	}
	// SPA fallback.
	f, err := fsys.Open("index.html")
	if err != nil {
		http.Error(w, "UI tidak ditemukan", http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.Copy(w, f)
}

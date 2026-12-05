package static

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	immutableCache = "public, max-age=31536000, immutable"
	assetCache     = "public, max-age=86400"
	htmlCache      = "no-cache"
	notFoundPage   = "404.html"
	hashedPrefix   = "/_astro/"
)

type file struct {
	name         string
	data         []byte
	contentType  string
	etag         string
	cacheControl string
}

type Handler struct {
	routes   map[string]*file
	notFound *file
}

func New(dist fs.FS) (*Handler, error) {
	handler := &Handler{routes: map[string]*file{}}

	err := fs.WalkDir(dist, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || isHidden(name) {
			return nil
		}
		data, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		loaded := newFile(name, data)
		for _, route := range routesFor(name) {
			handler.routes[route] = loaded
		}
		if name == notFoundPage {
			handler.notFound = loaded
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("static: %w", err)
	}
	if _, ok := handler.routes["/"]; !ok {
		return nil, fmt.Errorf("static: index.html missing from build output")
	}
	return handler, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	served, ok := h.routes[r.URL.Path]
	if !ok {
		h.serveNotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", served.contentType)
	w.Header().Set("Cache-Control", served.cacheControl)
	w.Header().Set("ETag", served.etag)
	http.ServeContent(w, r, served.name, time.Time{}, bytes.NewReader(served.data))
}

func (h *Handler) Has(route string) bool {
	_, ok := h.routes[route]
	return ok
}

func (h *Handler) serveNotFound(w http.ResponseWriter, r *http.Request) {
	if h.notFound == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", h.notFound.contentType)
	w.Header().Set("Cache-Control", htmlCache)
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = w.Write(h.notFound.data)
	}
}

func newFile(name string, data []byte) *file {
	sum := sha256.Sum256(data)
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	return &file{
		name:         name,
		data:         data,
		contentType:  contentType,
		etag:         `"` + hex.EncodeToString(sum[:8]) + `"`,
		cacheControl: cacheControlFor(name),
	}
}

func routesFor(name string) []string {
	route := "/" + name
	switch {
	case name == "index.html":
		return []string{"/"}
	case strings.HasSuffix(name, "/index.html"):
		dir := strings.TrimSuffix(route, "/index.html")
		return []string{dir, dir + "/"}
	case strings.HasSuffix(name, ".html") && name != notFoundPage:
		return []string{route, strings.TrimSuffix(route, ".html")}
	default:
		return []string{route}
	}
}

func cacheControlFor(name string) string {
	switch {
	case strings.HasPrefix("/"+name, hashedPrefix):
		return immutableCache
	case strings.HasSuffix(name, ".html"), strings.HasSuffix(name, ".json"):
		return htmlCache
	default:
		return assetCache
	}
}

func isHidden(name string) bool {
	for _, segment := range strings.Split(name, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

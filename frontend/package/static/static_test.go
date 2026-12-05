package static

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func distFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":               {Data: []byte("<h1>home</h1>")},
		"privacy/index.html":       {Data: []byte("<h1>privacy</h1>")},
		"about.html":               {Data: []byte("<h1>about</h1>")},
		"404.html":                 {Data: []byte("<h1>lost among the stars</h1>")},
		"_astro/app.Bx12.js":       {Data: []byte("console.log(1)")},
		"_astro/site.Cd34.css":     {Data: []byte("body{}")},
		"favicon.svg":              {Data: []byte("<svg></svg>")},
		"testimonials/one.webp":    {Data: []byte("RIFF....WEBP")},
		"robots":                   {Data: []byte("User-agent: *")},
		"deck.json":                {Data: []byte("[]")},
		".gitkeep":                 {Data: []byte("")},
		"_astro/.secret/notes.txt": {Data: []byte("hidden")},
	}
}

func newHandler(t *testing.T) *Handler {
	t.Helper()
	h, err := New(distFS())
	require.NoError(t, err)
	return h
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestServeHTTP_Routes(t *testing.T) {
	t.Parallel()

	h := newHandler(t)
	tests := []struct {
		path        string
		body        string
		contentType string
		cache       string
	}{
		{"/", "<h1>home</h1>", "text/html; charset=utf-8", htmlCache},
		{"/privacy", "<h1>privacy</h1>", "text/html; charset=utf-8", htmlCache},
		{"/privacy/", "<h1>privacy</h1>", "text/html; charset=utf-8", htmlCache},
		{"/about", "<h1>about</h1>", "text/html; charset=utf-8", htmlCache},
		{"/about.html", "<h1>about</h1>", "text/html; charset=utf-8", htmlCache},
		{"/_astro/app.Bx12.js", "console.log(1)", "text/javascript; charset=utf-8", immutableCache},
		{"/_astro/site.Cd34.css", "body{}", "text/css; charset=utf-8", immutableCache},
		{"/favicon.svg", "<svg></svg>", "image/svg+xml", assetCache},
		{"/testimonials/one.webp", "RIFF....WEBP", "image/webp", assetCache},
		{"/robots", "User-agent: *", "text/plain; charset=utf-8", assetCache},
		{"/deck.json", "[]", "application/json", htmlCache},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			w := get(h, http.MethodGet, tc.path)
			assert.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, tc.body, w.Body.String())
			assert.Equal(t, tc.contentType, w.Header().Get("Content-Type"))
			assert.Equal(t, tc.cache, w.Header().Get("Cache-Control"))
			assert.NotEmpty(t, w.Header().Get("ETag"))
		})
	}
}

func TestServeHTTP_NotFound(t *testing.T) {
	t.Parallel()

	h := newHandler(t)
	for _, path := range []string{"/nope", "/.gitkeep", "/_astro/.secret/notes.txt", "/privacy/index", "/../index.html"} {
		w := get(h, http.MethodGet, path)
		assert.Equal(t, http.StatusNotFound, w.Code, path)
		assert.Equal(t, "<h1>lost among the stars</h1>", w.Body.String(), path)
		assert.Equal(t, htmlCache, w.Header().Get("Cache-Control"))
	}

	head := get(h, http.MethodHead, "/nope")
	assert.Equal(t, http.StatusNotFound, head.Code)
	assert.Empty(t, head.Body.String())
}

func TestServeHTTP_NotFoundWithoutCustomPage(t *testing.T) {
	t.Parallel()

	h, err := New(fstest.MapFS{"index.html": {Data: []byte("home")}})
	require.NoError(t, err)
	w := get(h, http.MethodGet, "/nope")
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "404 page not found")
}

func TestServeHTTP_MethodsAndConditionalRequests(t *testing.T) {
	t.Parallel()

	h := newHandler(t)

	w := get(h, http.MethodPost, "/")
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, "GET, HEAD", w.Header().Get("Allow"))

	head := get(h, http.MethodHead, "/")
	assert.Equal(t, http.StatusOK, head.Code)
	assert.Empty(t, head.Body.String())

	etag := get(h, http.MethodGet, "/").Header().Get("ETag")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("If-None-Match", etag)
	cached := httptest.NewRecorder()
	h.ServeHTTP(cached, r)
	assert.Equal(t, http.StatusNotModified, cached.Code)
}

func TestHas(t *testing.T) {
	t.Parallel()

	h := newHandler(t)
	assert.True(t, h.Has("/privacy"))
	assert.False(t, h.Has("/.gitkeep"))
}

type brokenFS struct{}

func (brokenFS) Open(string) (fs.File, error) {
	return nil, errors.New("disk on fire")
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()

	_, err := New(fstest.MapFS{"about.html": {Data: []byte("x")}, ".gitkeep": {}})
	assert.EqualError(t, err, "static: index.html missing from build output")

	_, err = New(brokenFS{})
	assert.ErrorContains(t, err, "disk on fire")
}

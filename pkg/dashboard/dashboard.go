package dashboard

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed ui/*
var uiFS embed.FS

// Handler serves the dashboard UI.
type Handler struct {
	fs http.Handler
}

// NewHandler creates a new dashboard handler.
func NewHandler() *Handler {
	// Root of the embedded filesystem is "ui"
	subFS, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // This should never happen with valid embed
	}
	return &Handler{
		fs: http.FileServer(http.FS(subFS)),
	}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// If path is root or has no extension (likely a client-side route), serve index.html
	if r.URL.Path == "/" || !strings.Contains(r.URL.Path, ".") {
		r.URL.Path = "/"
	}
	h.fs.ServeHTTP(w, r)
}

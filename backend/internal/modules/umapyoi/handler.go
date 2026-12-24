package umapyoi

import (
	"net/http"

	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler serves the cached Umapyoi Umamusume character catalog for UmaDrafter draft rooms.
type Handler struct {
	client *Client
}

// NewHandler creates a Umapyoi HTTP Handler.
func NewHandler(client *Client) *Handler {
	return &Handler{client: client}
}

// RegisterRoutes mounts the public cached Umapyoi character catalog endpoint.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/public/umapyoi/characters", h.handleListCharacters)
}

func (h *Handler) handleListCharacters(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	chars, source := h.client.ListCharacters(r.Context(), q)
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"source":     source,
		"total":      len(chars),
		"characters": chars,
	})
}

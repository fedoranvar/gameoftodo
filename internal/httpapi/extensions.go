package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/httpapi/httpx"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

func (s *Server) registerExtensionRoutes(mux *routes) {
	mux.handle("GET /api/v1/extensions", signedIn.FullTokens().DemoDenied(), s.handleExtensions)
	mux.handle("PUT /api/v1/extensions/{plugin}/state", ownerOnly("manage extensions").FullTokens().Credential().DemoDenied(), s.handleExtensionState)
	mux.handle("GET /api/v1/extensions/{plugin}/methods/{method}", signedIn.FullTokens().DemoDenied(), s.handleExtensionMethod)
	mux.handle("PUT /api/v1/extensions/{plugin}/methods/{method}", signedIn.FullTokens().DemoDenied(), s.handleExtensionMethod)
}

func (s *Server) extensionAccess(w http.ResponseWriter, r *http.Request) bool {
	if s.set.Extensions == nil || opsync.Reached(r.Context()) {
		s.extensionError(w, extensions.ErrUnavailable)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	return true
}

func (s *Server) handleExtensions(w http.ResponseWriter, r *http.Request) {
	if !s.extensionAccess(w, r) {
		return
	}
	list, err := s.set.Extensions.List(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contractVersion": extensions.ContractVersion,
		"sdkMajor":        extensions.SDKMajor,
		"capabilities":    []string{"rest", "events", "mcp", "web-settings"},
		"extensions":      list,
	})
}

func (s *Server) handleExtensionState(w http.ResponseWriter, r *http.Request) {
	if !s.extensionAccess(w, r) {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpx.ReadJSONLimit(r, &input, 4096); err != nil || input.Enabled == nil {
		s.extensionError(w, extensions.ErrArguments)
		return
	}
	if err := s.set.Extensions.SetEnabled(r.Context(), r.PathValue("plugin"), *input.Enabled); err != nil {
		s.extensionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": *input.Enabled})
}

func (s *Server) handleExtensionMethod(w http.ResponseWriter, r *http.Request) {
	if !s.extensionAccess(w, r) {
		return
	}
	surface := extensions.RESTRead
	var args json.RawMessage
	if r.Method == http.MethodPut {
		surface = extensions.RESTWrite
		if err := httpx.ReadJSONLimit(r, &args, 32<<10); err != nil {
			s.extensionError(w, extensions.ErrArguments)
			return
		}
	}
	out, err := s.set.Extensions.Call(r.Context(), userFrom(r.Context()).ID, surface, r.PathValue("plugin"), r.PathValue("method"), args)
	if err != nil {
		s.extensionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) extensionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, extensions.ErrUnavailable):
		writeError(w, http.StatusNotFound, "not_found", "extension contribution unavailable")
	case errors.Is(err, extensions.ErrArguments):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, extensions.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, extensions.ErrExecution):
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	default:
		s.internal(w, err)
	}
}

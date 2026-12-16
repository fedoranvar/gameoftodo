package httpapi

import (
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpenTodoApp/opentodo/internal/auth"
	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/mcp"
)

func acceptsMCPEvents(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		media, options, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err == nil && media == "text/event-stream" {
			q, hasQuality := options["q"]
			quality, _ := strconv.ParseFloat(q, 64)
			if !hasQuality || quality > 0 {
				return true
			}
		}
	}
	return false
}

func (s *Server) streamExtensionChanges(w http.ResponseWriter, r *http.Request, u *auth.User, token auth.TokenInfo) {
	ctx := r.Context()
	caller, err := s.agentCaller(ctx, u, token)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !mcp.ExtensionCaller(ctx, caller) {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "event stream unavailable")
		return
	}
	select {
	case s.mcpStreams <- struct{}{}:
		defer func() { <-s.mcpStreams }()
	default:
		writeError(w, http.StatusServiceUnavailable, "busy", "MCP event streams are busy")
		return
	}
	registry := s.set.Extensions
	type catalog struct {
		surface string
		list    string
		names   []string
	}
	catalogs := []catalog{
		{surface: extensions.MCPTool, list: "tools"},
		{surface: extensions.MCPResource, list: "resources"},
		{surface: extensions.MCPPrompt, list: "prompts"},
	}
	rc := http.NewResponseController(w)
	update := func(notify bool) error {
		for i := range catalogs {
			c := &catalogs[i]
			entries, err := registry.Contributions(ctx, c.surface)
			if err != nil {
				return err
			}
			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				names = append(names, entry.PluginID+"."+entry.Name)
			}
			if notify && !slices.Equal(names, c.names) {
				if _, err := fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/%s/list_changed\"}\n\n", c.list); err != nil {
					return err
				}
			}
			c.names = names
		}
		return nil
	}
	changed := registry.Changes()
	if err := update(false); err != nil {
		s.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(content string) error {
		if _, err := fmt.Fprint(w, content); err != nil {
			return err
		}
		return rc.Flush()
	}
	if err := write("retry: 1000\n: subscribed\n\n"); err != nil {
		return
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(45 * time.Second)
	defer lifetime.Stop()
	bearer := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	authorized := func() bool {
		account, freshToken, err := s.auth.UserByTokenInfo(ctx, bearer)
		if err != nil || account == nil || account.ID != u.ID || freshToken.Workspaces != nil || !s.mcpSettings.Enabled(ctx) {
			return false
		}
		c, err := s.agentCaller(ctx, account, freshToken)
		return err == nil && mcp.ExtensionCaller(ctx, c)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-lifetime.C:
			return
		case <-heartbeat.C:
			if !authorized() || write(": keepalive\n\n") != nil {
				return
			}
		case <-changed:
			changed = registry.Changes()
			if !authorized() || update(true) != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

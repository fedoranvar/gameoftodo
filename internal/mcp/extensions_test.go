package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/OpenTodoApp/opentodo/internal/agenttools"
	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/store/storetest"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

func TestExtensionResourcesAndPrompts(t *testing.T) {
	db, _ := storetest.Open(t)
	ctx := t.Context()
	if _, err := db.Exec(`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`); err != nil {
		t.Fatal(err)
	}
	registry := extensions.New(db, nil)
	err := registry.Register(extensions.Plugin{
		Manifest: json.RawMessage(`{"contractVersion":1,"id":"example","name":"Example","description":"MCP test","version":"1.0.0","author":"Test","appMajor":1,"sdkMajor":1,"permissions":["mcp.resource","mcp.prompt"]}`),
		Methods: map[string][]extensions.Method{
			extensions.MCPResource: {{Name: "overview", Description: "Account overview",
				Run: func(_ context.Context, _ extensions.Data, _ map[string]json.RawMessage) (any, error) {
					return map[string]string{"result": "resource content"}, nil
				}}},
			extensions.MCPPrompt: {{Name: "explain", Description: "Explain the overview",
				Arguments: map[string]extensions.Argument{"note": {Type: "string", Required: true}},
				Run: func(_ context.Context, _ extensions.Data, args map[string]json.RawMessage) (any, error) {
					var text string
					err := json.Unmarshal(args["note"], &text)
					return text, err
				}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(opsync.NewService(db), Options{Extensions: registry})
	call := func(ctx context.Context, method, params string) string {
		t.Helper()
		raw, malformed := s.Handle(ctx, agenttools.Caller{UserID: "u", Scope: "read"}, []byte(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`))
		if malformed {
			t.Fatalf("malformed request: %s", raw)
		}
		return string(raw)
	}
	tools, resources, prompts := call(ctx, "tools/list", "{}"), call(ctx, "resources/list", "{}"), call(ctx, "prompts/list", "{}")
	if err := registry.SetEnabled(ctx, "example", true); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ method, params, contains string }{
		{"resources/list", "{}", "gameoftodo://extensions/example/overview"},
		{"resources/read", `{"uri":"gameoftodo://extensions/example/overview"}`, "resource content"},
		{"prompts/list", "{}", "gameoftodo.example.explain"},
		{"prompts/get", `{"name":"gameoftodo.example.explain","arguments":{"note":"prompt content"}}`, "prompt content"},
		{"prompts/get", `{"name":"gameoftodo.example.explain","arguments":{"note":3}}`, "-32602"},
	} {
		if got := call(ctx, test.method, test.params); !strings.Contains(got, test.contains) {
			t.Fatalf("%s = %s, expected %s", test.method, got, test.contains)
		}
	}
	restricted := opsync.WithReach(ctx, []string{"workspace"})
	if call(restricted, "resources/list", "{}") != resources || call(restricted, "prompts/list", "{}") != prompts {
		t.Fatal("account-wide contributions visible to a workspace token")
	}
	if got := call(restricted, "resources/read", `{"uri":"gameoftodo://extensions/example/overview"}`); !strings.Contains(got, "-32002") {
		t.Fatalf("workspace token could read resource: %s", got)
	}
	if err := registry.SetEnabled(ctx, "example", false); err != nil {
		t.Fatal(err)
	}
	if call(ctx, "tools/list", "{}") != tools || call(ctx, "resources/list", "{}") != resources || call(ctx, "prompts/list", "{}") != prompts {
		t.Fatal("base MCP catalogs changed")
	}
}

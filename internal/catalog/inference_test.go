package catalog

import (
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"

	"opencode-go-cliproxyapi/internal/config"
)

func TestOfficialCatalogRoutes(t *testing.T) {
	const body = `{"data":[
		{"id":"claude-haiku-5-5","type":"chat","recommended_api":"messages","api":{"messages":{"base_url":"https://opencode.ai/inference/go/anthropic/v1"}}},
		{"id":"minimax-m3.1-flash","type":"chat","recommended_api":"chat-completions","api":{"chat-completions":{"base_url":"https://opencode.ai/inference/go/openai/v1"}}},
		{"id":"gpt-6-luna","type":"chat","recommended_api":"responses","api":{"responses":{"base_url":"https://opencode.ai/inference/go/openai/v1"}}},
		{"id":"gemini-4-argon","type":"chat","recommended_api":"interactions","api":{"interactions":{"base_url":"https://opencode.ai/inference/go/google/v1beta"},"generate-content":{"base_url":"https://opencode.ai/inference/go/google/v1beta"}}},
		{"id":"gpt-decision","type":"decision"},
		{"id":"qwen-embedding","type":"embedding"},
		{"id":"gpt-untrusted","type":"chat","recommended_api":"responses","api":{"responses":{"base_url":"https://untrusted.test/v1"}}}
	]}`
	cfg, err := config.Load([]byte("api-keys:\n  - value: sk-test"))
	if err != nil {
		t.Fatal(err)
	}
	client := &fakeClient{resp: pluginapi.HTTPResponse{StatusCode: 200, Body: []byte(body)}}
	mgr := New(cfg, client)
	mustRefresh(t, mgr)
	if client.gotReq.URL != config.DefaultCatalogURL || client.gotReq.Headers.Get("Authorization") != "" {
		t.Fatalf("unexpected public catalog request URL or credentials header")
	}
	if got := len(mgr.Models()); got != 4 {
		t.Fatalf("routable models = %d, want 4", got)
	}
	if unsupported := mgr.Unsupported(); len(unsupported) != 1 || unsupported[0].UpstreamID != "gpt-untrusted" {
		t.Fatalf("unexpected exclusions: %+v", unsupported)
	}
	for _, tc := range []struct {
		model, format string
		route         Route
		base          string
	}{
		{"claude-haiku-5-5", "claude", RouteMessages, "https://opencode.ai/inference/go/anthropic/v1"},
		{"minimax-m3.1-flash", "openai", RouteChatCompletions, "https://opencode.ai/inference/go/openai/v1"},
		{"gpt-6-luna", "openai-response", RouteResponses, "https://opencode.ai/inference/go/openai/v1"},
		{"gemini-4-argon", "interactions", RouteInteractions, "https://opencode.ai/inference/go/google/v1beta"},
		{"gemini-4-argon", "gemini", RouteGenerateContent, "https://opencode.ai/inference/go/google/v1beta"},
		{"gemini-4-argon", "openai-response", RouteResponses, "https://opencode.ai/inference/go/openai/v1"},
	} {
		rec, _ := mgr.Lookup("opencode-go/" + tc.model)
		rec, ok := rec.ForClient(tc.format, cfg.Protocols)
		if !ok || rec.Protocol != tc.route || rec.UpstreamBase != tc.base {
			t.Errorf("%s/%s: route=%s base=%s ok=%t", tc.model, tc.format, rec.Protocol, rec.UpstreamBase, ok)
		}
	}
}

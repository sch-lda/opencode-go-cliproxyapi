package plugin

import (
	"bytes"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"

	"opencode-go-cliproxyapi/internal/catalog"
)

func TestGeminiNativeRequestAndStreaming(t *testing.T) {
	const base = "https://opencode.ai/inference/go/google/v1beta"
	for _, tc := range []struct {
		name, format, input, url, upstreamEvent, clientChunk string
		route                                                catalog.Route
	}{
		{"generate-content", "gemini",
			`{"contents":[{"parts":[{"text":"hello"}]}]}`,
			base + "/models/gemini-4-argon:streamGenerateContent?alt=sse",
			"data: {\"candidates\":[]}\n\n", `{"candidates":[]}`, catalog.RouteGenerateContent},
		{"interactions", "interactions",
			`{"model":"opencode-go/gemini-4-argon","input":"hello"}`,
			base + "/interactions",
			"event: interaction.completed\ndata: {}\n\n", "event: interaction.completed\ndata: {}\n\n", catalog.RouteInteractions},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &resolvedExecution{rec: catalog.ModelRecord{
				UpstreamID: "gemini-4-argon", Protocol: tc.route, UpstreamBase: base, EndpointPath: tc.route.EndpointPath(),
			}, key: "sk-test"}
			req, eErr := res.upstreamRequest(executorRequest{ExecutorRequest: pluginapi.ExecutorRequest{
				SourceFormat: tc.format, OriginalRequest: []byte(tc.input),
			}}, "session-id", true)
			if eErr != nil {
				t.Fatal(eErr)
			}
			if req.URL != tc.url || req.Headers.Get("Authorization") != "Bearer sk-test" {
				t.Fatalf("incorrect upstream path or authentication: %s", req.URL)
			}
			if tc.route == catalog.RouteInteractions && (!bytes.Contains(req.Body, []byte(`"model":"gemini-4-argon"`)) ||
				!bytes.Contains(req.Body, []byte(`"stream":true`))) {
				t.Fatalf("interactions request did not rewrite model and stream: %s", req.Body)
			}
			converter := newStreamConverter(tc.route, tc.format)
			event := []byte(tc.upstreamEvent)
			if out, _, err := converter.Feed(event[:5]); len(out) > 0 || err != nil {
				t.Fatalf("partial frame returned %q, %v", out, err)
			}
			out, _, err := converter.Feed(event[5:])
			if err != nil || len(out) != 1 || string(out[0]) != tc.clientChunk {
				t.Fatalf("unexpected client chunk %q, %v", out, err)
			}
		})
	}
}

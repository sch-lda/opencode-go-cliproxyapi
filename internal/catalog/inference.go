package catalog

import (
	"encoding/json"
	"strings"

	"opencode-go-cliproxyapi/internal/config"
)

type advertisedAPI struct {
	BaseURL string `json:"base_url"`
}

var inferenceRoutes = [...]Route{
	RouteChatCompletions, RouteResponses, RouteMessages, RouteGenerateContent, RouteInteractions,
}

func officialInferenceBase(route Route) string {
	switch route {
	case RouteChatCompletions, RouteResponses:
		return "https://opencode.ai/inference/go/openai/v1"
	case RouteMessages:
		return "https://opencode.ai/inference/go/anthropic/v1"
	case RouteGenerateContent, RouteInteractions:
		return "https://opencode.ai/inference/go/google/v1beta"
	default:
		return ""
	}
}

func inferenceOptions(model rawModel, configuredBase string) (map[Route]string, bool) {
	var endpoints map[Route]json.RawMessage
	_ = json.Unmarshal(model.API, &endpoints)
	advertised := model.RecommendedAPI != ""
	options := make(map[Route]string)
	for _, route := range inferenceRoutes {
		raw, ok := endpoints[route]
		if !ok {
			continue
		}
		advertised = true
		if configuredBase != config.DefaultBaseURL {
			options[route] = configuredBase
			continue
		}
		// Catalog metadata cannot redirect an authenticated inference request.
		base := officialInferenceBase(route)
		var api advertisedAPI
		if json.Unmarshal(raw, &api) == nil && strings.TrimRight(api.BaseURL, "/") == base {
			options[route] = base
		}
	}
	return options, advertised
}

func firstEnabledRoute(options map[Route]string, protocols config.Protocols) Route {
	for _, route := range inferenceRoutes {
		if options[route] != "" && ProtocolEnabled(protocols, route) {
			return route
		}
	}
	return ""
}

// GoogleNative reports whether the endpoint uses the native Gemini wire format.
func (r Route) GoogleNative() bool {
	return r == RouteGenerateContent || r == RouteInteractions
}

// ForClient switches wire formats when the plugin cannot translate one side
// locally. OpenCode handles cross-format translation for official chat models.
func (rec ModelRecord) ForClient(format string, protocols config.Protocols) (ModelRecord, bool) {
	var wanted Route
	switch format {
	case "openai":
		wanted = RouteChatCompletions
	case "openai-response":
		wanted = RouteResponses
	case "claude":
		wanted = RouteMessages
	case "gemini":
		wanted = RouteGenerateContent
	case "interactions":
		wanted = RouteInteractions
	default:
		return rec, false
	}

	if wanted == rec.Protocol || (!wanted.GoogleNative() && !rec.Protocol.GoogleNative()) {
		return rec, true
	}
	if !ProtocolEnabled(protocols, wanted) {
		return rec, false
	}
	base := rec.options[wanted]
	if base == "" && rec.officialChat && wanted != RouteInteractions {
		base = officialInferenceBase(wanted)
	}
	if base == "" {
		return rec, false
	}
	rec.Protocol, rec.UpstreamBase, rec.EndpointPath = wanted, base, wanted.EndpointPath()
	return rec, true
}

// UsesOfficialInference reports whether the resolved route uses an OpenCode
// inference endpoint that authenticates with an Authorization bearer header.
func (rec ModelRecord) UsesOfficialInference() bool {
	return rec.UpstreamBase != "" && rec.UpstreamBase == officialInferenceBase(rec.Protocol)
}

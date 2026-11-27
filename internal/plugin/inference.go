package plugin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"

	"opencode-go-cliproxyapi/internal/adapter/shared"
	"opencode-go-cliproxyapi/internal/catalog"
	"opencode-go-cliproxyapi/internal/errclass"
)

var googleModelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func (res *resolvedExecution) upstreamRequest(req executorRequest, sessionID string, stream bool) (pluginapi.HTTPRequest, *errclass.Error) {
	rec := res.rec
	base := rec.UpstreamBase
	if base == "" {
		base = res.cfg.BaseURL
	}
	endpoint := rec.EndpointPath
	var body []byte
	var eErr *errclass.Error
	if rec.Protocol.GoogleNative() {
		body, eErr = googleRequestBody(rec, req.OriginalRequest, stream)
		if rec.Protocol == catalog.RouteGenerateContent {
			if !googleModelID.MatchString(rec.UpstreamID) {
				return pluginapi.HTTPRequest{}, errclass.Translation("invalid Gemini upstream model ID")
			}
			action := ":generateContent"
			if stream {
				action = ":streamGenerateContent?alt=sse"
			}
			endpoint = strings.TrimRight(endpoint, "/") + "/" + rec.UpstreamID + action
		}
	} else {
		body, eErr = buildUpstreamRequest(rec.Protocol, rec.UpstreamID, req.SourceFormat, req.OriginalRequest, rec.Thinking, &res.tools)
	}
	if eErr != nil {
		return pluginapi.HTTPRequest{}, eErr
	}
	headers := upstreamAuthHeaders(rec.Protocol, res.key, sessionID)
	headers.Set("Content-Type", "application/json")
	if rec.Protocol == catalog.RouteMessages && rec.UsesOfficialInference() {
		headers.Del("x-api-key")
		headers.Set("Authorization", "Bearer "+res.key)
	}
	return pluginapi.HTTPRequest{
		Method: http.MethodPost, URL: catalog.JoinUpstreamURL(base, endpoint),
		Headers: headers, Body: body,
	}, nil
}

func googleRequestBody(rec catalog.ModelRecord, input []byte, stream bool) ([]byte, *errclass.Error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(input, &payload); err != nil || payload == nil {
		return nil, errclass.Translation("malformed Gemini request JSON")
	}
	if rec.Protocol == catalog.RouteGenerateContent {
		delete(payload, "model") // GenerateContent carries the model in its URL.
	} else {
		delete(payload, "agent") // CPA selected a model for this execution.
		payload["model"], _ = json.Marshal(rec.UpstreamID)
		payload["stream"], _ = json.Marshal(stream)
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, errclass.Translation("cannot encode Gemini request JSON")
	}
	return out, nil
}

type googleStream struct {
	framer       *shared.SSEFramer
	interactions bool
}

func (s *googleStream) Feed(chunk []byte) ([][]byte, bool, *errclass.Error) {
	s.framer.Push(chunk)
	var events [][]byte
	for {
		_, data, raw, ok := s.framer.Next()
		if !ok {
			return events, false, nil
		}
		if s.interactions {
			// CPA forwards the event name and JSON body of Interactions frames.
			events = append(events, raw)
		} else if data != "" {
			// CPA's GenerateContent handler adds the SSE envelope itself.
			var body bytes.Buffer
			if err := json.Compact(&body, []byte(data)); err != nil {
				return events, false, errclass.Translation("malformed streaming GenerateContent response")
			}
			events = append(events, body.Bytes())
		}
	}
}

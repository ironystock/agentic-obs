package mcp

import (
	"fmt"
	"net/url"

	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ConfirmDestructive implements MCP 2026-07-28 SEP-2322 Multi Round-Trip Request (MRTR)
// Form Elicitation to confirm high-impact actions (starting/stopping live streams, removing
// scenes/presets/rules, or destructive Code Mode obs.call() invocations).
//
// Protocol compatibility:
//   - On MCP 2026-07-28 clients: returns an InputRequests result; the client fulfills the
//     elicitation and retries the tool call with InputResponses[key] populated.
//   - On legacy (<2026-07-28) clients: go-sdk's serverMultiRoundTripMiddleware transparently
//     translates InputRequests into a server-initiated elicitation/create request and retries.
//   - On clients that do not advertise elicitation capability: gracefully allows execution.
func (s *Server) ConfirmDestructive(req *mcpsdk.CallToolRequest, key, message string) (confirmed bool, needsInput *mcpsdk.CallToolResult) {
	if req == nil || req.Params == nil {
		return true, nil
	}
	if !clientSupportsFormElicitation(req) {
		return true, nil
	}

	if key == "" {
		key = "confirm_destructive"
	}

	if resp, ok := req.Params.InputResponses[key]; ok {
		el, ok := resp.(*mcpsdk.ElicitResult)
		if !ok || el == nil || el.Action != "accept" {
			return false, nil
		}
		if el.Content != nil {
			if v, exists := el.Content["confirmed"].(bool); exists {
				return v, nil
			}
		}
		return true, nil
	}

	return false, &mcpsdk.CallToolResult{
		InputRequests: mcpsdk.InputRequestMap{
			key: &mcpsdk.ElicitParams{
				Mode:    "form",
				Message: message,
				RequestedSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"confirmed": map[string]any{
							"type":        "boolean",
							"title":       "Confirm action",
							"description": "Check to confirm this broadcast/destructive operation",
						},
					},
					"required": []string{"confirmed"},
				},
			},
		},
		RequestState: "confirm:" + key,
	}
}

// CheckURLSetupElicitation uses MCP 2026-07-28 SEP-2322 URL-Mode Elicitation so OBS WebSocket
// passwords are entered on the local /setup page straight into the OS keyring and NEVER pass
// through the LLM context. Returns nil if URL elicitation is unavailable or already answered.
func (s *Server) CheckURLSetupElicitation(req *mcpsdk.CallToolRequest, instance string) *mcpsdk.CallToolResult {
	if req == nil || req.Params == nil || !s.cfg.Web.Enabled {
		return nil
	}
	if !clientSupportsURLElicitation(req) {
		return nil
	}
	if _, alreadyTried := req.Params.InputResponses["obs_setup"]; alreadyTried {
		return nil
	}

	setupURL := fmt.Sprintf("%s/setup?instance=%s", s.cfg.Web.BaseURL(), url.QueryEscape(instance))
	return &mcpsdk.CallToolResult{
		InputRequests: mcpsdk.InputRequestMap{
			"obs_setup": &mcpsdk.ElicitParams{
				Mode:          "url",
				ElicitationID: uuid.NewString(),
				URL:           setupURL,
				Message:       fmt.Sprintf("OBS instance %q is disconnected or needs credentials. Open the local setup page to configure host, port, and password securely in your OS keyring.", instance),
			},
		},
		RequestState: "setup:" + instance,
	}
}

func clientSupportsFormElicitation(req *mcpsdk.CallToolRequest) bool {
	if req == nil {
		return false
	}
	caps := req.ClientCapabilities()
	if caps == nil || caps.Elicitation == nil {
		return false
	}
	return caps.Elicitation.Form != nil || caps.Elicitation.URL == nil
}

func clientSupportsURLElicitation(req *mcpsdk.CallToolRequest) bool {
	if req == nil {
		return false
	}
	caps := req.ClientCapabilities()
	return caps != nil && caps.Elicitation != nil && caps.Elicitation.URL != nil
}

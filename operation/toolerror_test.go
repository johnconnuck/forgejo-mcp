// SPDX-License-Identifier: GPL-3.0-or-later

package operation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/operation/actions"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/operation/pull"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/operation/repo"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/flag"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/forgejo"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/to"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// failingForge is a Forgejo that answers the repository "missing" with 404,
// "forbidden" with 403, "broken" with a proxy's 502 page and "refused" with 401.
func failingForge(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"16.0.3"}`))
		case strings.Contains(r.URL.Path, "/missing"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"The target couldn't be found.","url":"https://forge.invalid/api/swagger"}`))
		case strings.Contains(r.URL.Path, "/forbidden"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"user should have write permission"}`))
		case strings.Contains(r.URL.Path, "/broken"):
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`bad gateway`))
		case strings.Contains(r.URL.Path, "/refused"):
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"nope"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	savedURL, savedToken, require := flag.URL, flag.Token, forgejo.RequireRequestToken()
	flag.URL, flag.Token = srv.URL, acceptedToken
	forgejo.SetRequireRequestToken(false)
	forgejo.ResetClientForTesting()
	t.Cleanup(func() {
		flag.URL, flag.Token = savedURL, savedToken
		forgejo.SetRequireRequestToken(require)
		forgejo.ResetClientForTesting()
	})
}

type toolReply struct {
	Result *struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// callOn runs one tool call through a server with the production middleware.
func callOn(ctx context.Context, t *testing.T, s *server.MCPServer, name, args string) toolReply {
	t.Helper()
	raw, err := json.Marshal(s.HandleMessage(ctx, []byte(fmt.Sprintf(
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))))
	if err != nil {
		t.Fatalf("marshal reply: %v", err)
	}
	var reply toolReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return reply
}

func productionToolServer() *server.MCPServer {
	s := newMCPServer("tool-error-test")
	pull.RegisterTool(s)
	repo.RegisterTool(s)
	actions.RegisterTool(s)
	return s
}

// A Forgejo HTTP error is a tool result, for the operator's credential (stdio)
// and for a per-request token, over the SDK and over the raw-HTTP helpers.
func TestForgejoHTTPErrorsAreToolResults(t *testing.T) {
	cases := []struct {
		name, tool, args, want string
	}{
		{"SDK 404", "get_pull_request_by_index", `{"owner":"o","repo":"missing","index":7}`,
			"Forgejo returned HTTP 404 Not Found: The target couldn't be found."},
		{"SDK 403", "get_pull_request_by_index", `{"owner":"o","repo":"forbidden","index":7}`,
			"Forgejo returned HTTP 403 Forbidden: user should have write permission"},
		{"SDK 502 without JSON", "get_pull_request_by_index", `{"owner":"o","repo":"broken","index":7}`,
			"Forgejo returned HTTP 502 Bad Gateway: bad gateway"},
		{"SDK status-only method", "delete_file", `{"owner":"o","repo":"missing","filePath":"f","message":"m","branch_name":"main","sha":"abc"}`,
			"Forgejo returned HTTP 404 Not Found: The target couldn't be found."},
		{"raw 404", "get_action_job_logs", `{"owner":"o","repo":"missing","job_id":7}`,
			"Forgejo returned HTTP 404 Not Found: The target couldn't be found."},
		{"raw 403", "get_action_job_logs", `{"owner":"o","repo":"forbidden","job_id":7}`,
			"Forgejo returned HTTP 403 Forbidden: user should have write permission"},
	}
	contexts := map[string]context.Context{
		"operator token":    context.Background(),
		"per-request token": forgejo.WithToken(context.Background(), acceptedToken),
	}
	for credential, ctx := range contexts {
		for _, tc := range cases {
			t.Run(credential+"/"+tc.name, func(t *testing.T) {
				failingForge(t)
				reply := callOn(ctx, t, productionToolServer(), tc.tool, tc.args)
				if reply.Error != nil || reply.Result == nil || !reply.Result.IsError || len(reply.Result.Content) != 1 {
					t.Fatalf("reply = %+v / %+v, want a result with isError", reply.Result, reply.Error)
				}
				if got := reply.Result.Content[0].Text; got != tc.want {
					t.Fatalf("text = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestAnArgumentErrorStaysAProtocolError(t *testing.T) {
	failingForge(t)
	reply := callOn(context.Background(), t, productionToolServer(), "get_action_job_logs", `{"owner":"o","repo":"r"}`)
	if reply.Result != nil || reply.Error == nil || reply.Error.Code != mcp.INTERNAL_ERROR ||
		!strings.Contains(reply.Error.Message, "job_id") {
		t.Fatalf("reply = %+v / %+v, want a -32603 error naming job_id", reply.Result, reply.Error)
	}
}

type typedError struct{}

func (typedError) Error() string { return "typed" }

func (typedError) JSONRPCError() mcp.JSONRPCError {
	return mcp.JSONRPCError{JSONRPC: mcp.JSONRPC_VERSION, Error: mcp.NewJSONRPCErrorDetails(-32099, "typed", nil)}
}

// Only the error that is Forgejo's answer is converted: not an internal fault
// after a tolerated 404, not an error that bypassed to.ErrorResult, not a
// typed JSON-RPC error and not a 401.
func TestOtherErrorsStayProtocolErrors(t *testing.T) {
	sdkGet := func(ctx context.Context, name string) error {
		client, err := forgejo.Client(ctx)
		if err != nil {
			return err
		}
		_, _, err = client.GetRepo("o", name)
		return err
	}
	rawGet := func(ctx context.Context, name string) error {
		return forgejo.DoJSON(ctx, http.MethodGet, forgejo.APIPath("repos", "o", name), nil, nil)
	}
	cases := []struct {
		name   string
		handle func(context.Context) (*mcp.CallToolResult, error)
		code   int
		want   string
	}{
		{"internal fault after a tolerated 404", func(ctx context.Context) (*mcp.CallToolResult, error) {
			if sdkGet(ctx, "missing") == nil || rawGet(ctx, "missing") == nil {
				return mcp.NewToolResultText("the requests did not fail"), nil
			}
			return to.ErrorResult(fmt.Errorf("decode: %w", errors.New("internal fault")))
		}, mcp.INTERNAL_ERROR, "internal fault"},
		{"not reported through ErrorResult", func(ctx context.Context) (*mcp.CallToolResult, error) {
			return nil, sdkGet(ctx, "missing")
		}, mcp.INTERNAL_ERROR, "couldn't be found"},
		{"typed JSON-RPC error", func(ctx context.Context) (*mcp.CallToolResult, error) {
			return to.ErrorResult(errors.Join(server.NewHandlerError(typedError{}), rawGet(ctx, "missing")))
		}, -32099, "typed"},
		{"SDK 401", func(ctx context.Context) (*mcp.CallToolResult, error) {
			return to.ErrorResult(sdkGet(ctx, "refused"))
		}, mcp.INTERNAL_ERROR, forgejo.RejectedCredentialMessage},
		{"raw 401", func(ctx context.Context) (*mcp.CallToolResult, error) {
			return to.ErrorResult(rawGet(ctx, "refused"))
		}, mcp.INTERNAL_ERROR, forgejo.RejectedCredentialMessage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			failingForge(t)
			s := newMCPServer("tool-error-test")
			s.AddTool(mcp.NewTool("probe"), func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return tc.handle(ctx)
			})
			reply := callOn(context.Background(), t, s, "probe", `{}`)
			if reply.Result != nil || reply.Error == nil || reply.Error.Code != tc.code ||
				!strings.Contains(reply.Error.Message, tc.want) {
				t.Fatalf("reply = %+v / %+v, want error %d containing %q", reply.Result, reply.Error, tc.code, tc.want)
			}
		})
	}
}

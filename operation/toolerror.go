// SPDX-License-Identifier: GPL-3.0-or-later

package operation

import (
	"context"
	"errors"
	"net/http"

	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/forgejo"
	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/to"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// forgejoErrorToolMiddleware answers a tool call that failed on Forgejo's HTTP
// error response with a result that has isError set, carrying the status and
// Forgejo's message. Every other error is passed on and stays a JSON-RPC
// protocol error, so no internal error text becomes part of a result.
func forgejoErrorToolMiddleware(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		answers := &forgejo.Answers{}
		result, err := next(forgejo.WithAnswers(ctx, answers), request)
		if answer, ok := forgejoAnswer(err, answers); ok {
			return mcp.NewToolResultError(answer.Text()), nil
		}
		return result, err
	}
}

// forgejoAnswer returns the Forgejo error response err stands for, if the
// handler reported err through to.ErrorResult and it is one. A raw-HTTP helper
// says so in the error's type. An SDK error has none, so its innermost text has
// to be that of an answer recorded during this call.
func forgejoAnswer(err error, answers *forgejo.Answers) (forgejo.Answer, bool) {
	// A typed JSON-RPC error, such as server.NewHandlerError, is meant as one.
	var typed server.JSONRPCErrorProvider
	if !to.IsReported(err) || errors.As(err, &typed) {
		return forgejo.Answer{}, false
	}
	var httpErr *forgejo.HTTPError
	if errors.As(err, &httpErr) {
		// A 401 is a refused credential, see rejection.go.
		return httpErr.Answer(), httpErr.StatusCode >= http.StatusBadRequest && httpErr.StatusCode != http.StatusUnauthorized
	}
	root := err
	for inner := errors.Unwrap(root); inner != nil; inner = errors.Unwrap(root) {
		root = inner
	}
	return answers.BySDKError(root.Error())
}

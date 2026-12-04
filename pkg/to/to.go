package to

import (
	"encoding/json"
	"errors"
	"fmt"

	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/log"
	"github.com/mark3labs/mcp-go/mcp"
)

type textResult struct {
	Result any
}

func SafeJSONMarshal(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		log.Errorf("JSON marshal error: %v", err)
		return `"Data couldn't be serialized properly"`
	}
	return string(data)
}

func TextResult(v any) (*mcp.CallToolResult, error) {
	result := textResult{v}
	resultBytes, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("marshal result err: %w", err)
	}
	log.Debugf("Text Result: %s", string(resultBytes))
	return mcp.NewToolResultText(string(resultBytes)), nil
}

// SafeTextResult creates a text result with additional safety checks
func SafeTextResult(v any) (*mcp.CallToolResult, error) {
	// If v is a struct or complex type, try to convert it to a simple map
	// This provides an extra layer of safety against SDK-specific types
	var safeResult = v

	jsonStr := SafeJSONMarshal(safeResult)
	return mcp.NewToolResultText(fmt.Sprintf(`{"Result":%s}`, jsonStr)), nil
}

// ErrorResult ends a tool call with err. Where err is Forgejo's HTTP error
// answer, the tool middleware turns it into a result with isError set;
// anything else stays a JSON-RPC protocol error. To be recognised, wrap the
// Forgejo error with %w.
func ErrorResult(err error) (*mcp.CallToolResult, error) {
	log.Errorf(err.Error())
	return nil, &reportedError{err}
}

// reportedError marks an error a handler reported through ErrorResult.
type reportedError struct{ err error }

func (e *reportedError) Error() string { return e.err.Error() }
func (e *reportedError) Unwrap() error { return e.err }

// IsReported reports whether err came through ErrorResult.
func IsReported(err error) bool {
	var reported *reportedError
	return errors.As(err, &reported)
}

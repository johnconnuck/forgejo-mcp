// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// maxRecordedBody bounds the error body read to record an answer. A larger
// body is passed on untouched and not recorded.
const maxRecordedBody = 1 << 20

// maxAnswerMessage bounds Forgejo's message in a tool result.
const maxAnswerMessage = 1024

// Answer is one HTTP error response Forgejo gave.
type Answer struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// SDKError is the text of the error the SDK builds from this response. It
	// is only used for matching: it may repeat the request, so it is never
	// shown to the caller.
	SDKError string
	// Message is Forgejo's message, safe to show to the caller.
	Message string
}

// Text describes the answer as the status and Forgejo's message.
func (a Answer) Text() string {
	text := fmt.Sprintf("Forgejo returned HTTP %d", a.StatusCode)
	if status := http.StatusText(a.StatusCode); status != "" {
		text += " " + status
	}
	if a.Message != "" {
		text += ": " + a.Message
	}
	return text
}

// Answer is the response behind e, without the request it answered.
func (e *HTTPError) Answer() Answer {
	return Answer{StatusCode: e.StatusCode, Message: answerMessage([]byte(e.Body))}
}

// answerMessage is the "message" of a Forgejo error body, or the body itself
// where there is none, as from a proxy in front of Forgejo.
func answerMessage(body []byte) string {
	message := string(body)
	var parsed map[string]any
	if json.Unmarshal(body, &parsed) == nil {
		if m, ok := parsed["message"]; ok {
			message = fmt.Sprint(m)
		}
	}
	message = strings.TrimSpace(message)
	if len(message) > maxAnswerMessage {
		message = strings.ToValidUTF8(message[:maxAnswerMessage], "") + "…"
	}
	return message
}

// sdkErrorText mirrors statusCodeToErr of the Forgejo SDK, which builds the
// error of a non-2xx response. TestRecordedAnswersMatchTheSDKError fails if an
// SDK upgrade rewords it.
func sdkErrorText(req *http.Request, resp *http.Response, body []byte) string {
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Sprintf("unknown API Error: %d\nRequest: '%s' with '%s' method and '%s' body",
			resp.StatusCode, req.URL.Path, req.Method, string(body))
	}
	if m, ok := parsed["message"]; ok {
		return fmt.Sprintf("%v", m)
	}
	return fmt.Sprintf("%s: %s", resp.Status, string(body))
}

// Answers collects the HTTP error responses Forgejo gave while one call was
// served. The SDK returns an error that carries neither the status nor a type,
// so this is how a failed call is later recognised as Forgejo's answer.
type Answers struct {
	mu   sync.Mutex
	list []Answer
}

func (a *Answers) add(answer Answer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.list = append(a.list, answer)
}

// BySDKError returns the most recent answer whose SDK error reads text. SDK
// methods that only look at the status report it as "unexpected Status: N".
func (a *Answers) BySDKError(text string) (Answer, bool) {
	if a == nil {
		return Answer{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := len(a.list) - 1; i >= 0; i-- {
		if a.list[i].SDKError == text || text == fmt.Sprintf("unexpected Status: %d", a.list[i].StatusCode) {
			return a.list[i], true
		}
	}
	return Answer{}, false
}

type answersContextKey struct{}

// WithAnswers attaches a to ctx. Client(ctx) then returns a client whose
// requests carry ctx, for the operator's credential too.
func WithAnswers(ctx context.Context, a *Answers) context.Context {
	return context.WithValue(ctx, answersContextKey{}, a)
}

// AnswersFrom returns the Answers attached to ctx, or nil.
func AnswersFrom(ctx context.Context) *Answers {
	a, _ := ctx.Value(answersContextKey{}).(*Answers)
	return a
}

// answerTransport records the error responses to requests whose context
// carries Answers, and leaves each response as it was. A 401 is not recorded:
// it is a refused credential, which rejection.go deals with.
type answerTransport struct {
	base http.RoundTripper
}

func (t *answerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	answers := AnswersFrom(req.Context())
	if err != nil || answers == nil || resp.StatusCode < http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return resp, err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	rest := io.Reader(resp.Body)
	if readErr != nil {
		rest = replayedError{readErr}
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(body), rest), resp.Body}
	if readErr != nil || len(body) > maxRecordedBody {
		return resp, nil
	}
	token, _ := strings.CutPrefix(req.Header.Get("Authorization"), "token ")
	answers.add(Answer{
		StatusCode: resp.StatusCode,
		SDKError:   sdkErrorText(req, resp, body),
		Message:    answerMessage([]byte(redactTokenString(string(body), token))),
	})
	return resp, nil
}

// replayedError repeats the error that ended an earlier read.
type replayedError struct{ err error }

func (r replayedError) Read([]byte) (int, error) { return 0, r.err }

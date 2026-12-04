// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo

import (
	"context"
	"sync"
)

// Answer is one HTTP error response Forgejo gave to an SDK request.
type Answer struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// SDKError is the text of the error the SDK builds from this response.
	SDKError string
	// Message is Forgejo's message, safe to show to the caller.
	Message string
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

// BySDKError returns the most recent answer whose SDK error reads text.
func (a *Answers) BySDKError(text string) (Answer, bool) {
	if a == nil {
		return Answer{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := len(a.list) - 1; i >= 0; i-- {
		if a.list[i].SDKError == text {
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

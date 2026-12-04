// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"git.b4mad.industries/agentic-forges/forgejo-mcp/v3/pkg/flag"
)

// A call that collects answers gets its own client for the operator's
// credential, and building it does not ask Forgejo for the version each time.
func TestOperatorClientForACallAsksForTheVersionOnlyOnce(t *testing.T) {
	var versionRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/version" {
			versionRequests.Add(1)
		}
		if got := r.Header.Get("Authorization"); r.URL.Path != "/api/v1/version" && got != "token operator" {
			t.Errorf("Authorization = %q, want the operator token", got)
		}
		_, _ = w.Write([]byte(`{"version":"16.0.3","id":1}`))
	}))
	t.Cleanup(srv.Close)
	savedURL, savedToken, require, savedVersion := flag.URL, flag.Token, RequireRequestToken(), knownServerVersion()
	flag.URL, flag.Token = srv.URL, "operator"
	SetRequireRequestToken(false)
	SetServerVersion("")
	ResetClientForTesting()
	t.Cleanup(func() {
		flag.URL, flag.Token = savedURL, savedToken
		SetRequireRequestToken(require)
		SetServerVersion(savedVersion)
		ResetClientForTesting()
	})

	shared, err := Client(context.Background())
	if err != nil {
		t.Fatalf("shared client: %v", err)
	}
	built := versionRequests.Load()

	for range 3 {
		ctx, cancel := context.WithCancel(WithAnswers(context.Background(), &Answers{}))
		c, err := Client(ctx)
		if err != nil {
			t.Fatalf("per-call client: %v", err)
		}
		if c == shared {
			t.Fatal("a call that collects answers got the shared client")
		}
		// Like the shared client, it does not abort with the call's context.
		cancel()
		if _, _, err := c.GetMyUserInfo(); err != nil {
			t.Fatalf("request: %v", err)
		}
	}
	if got := versionRequests.Load() - built; got != 1 {
		t.Fatalf("version requests for three calls = %d, want 1", got)
	}
	again, err := Client(context.Background())
	if err != nil || again != shared {
		t.Fatalf("shared client replaced: %v", err)
	}
}

// The recorded SDK error text must be the one the SDK really returns, or SDK
// errors are no longer recognised as Forgejo's answer. What is shown to the
// caller is Forgejo's message, without the token.
func TestRecordedAnswersMatchTheSDKError(t *testing.T) {
	const token = "secret-token-canary"
	cases := map[string]struct {
		body, message string
	}{
		"message":    {`{"message":"no such thing"}`, "no such thing"},
		"empty":      {`{"message":""}`, ""},
		"no message": {`{"errors":["x"]}`, `{"errors":["x"]}`},
		"not JSON":   {`upstream down`, "upstream down"},
		"echo":       {`{"message":"bad ` + token + `"}`, "bad " + redactedToken},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/version" {
					_, _ = w.Write([]byte(`{"version":"16.0.3"}`))
					return
				}
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			savedURL := flag.URL
			flag.URL = srv.URL
			t.Cleanup(func() { flag.URL = savedURL })

			answers := &Answers{}
			c, err := Client(WithToken(WithAnswers(context.Background(), answers), token))
			if err != nil {
				t.Fatalf("client: %v", err)
			}
			_, _, err = c.GetMyUserInfo()
			if err == nil {
				t.Fatal("want an error")
			}
			answer, ok := answers.BySDKError(err.Error())
			if !ok {
				t.Fatalf("no recorded answer for the SDK error %q", err)
			}
			if answer.StatusCode != http.StatusConflict || answer.Message != tc.message {
				t.Fatalf("answer = %d %q, want 409 %q", answer.StatusCode, answer.Message, tc.message)
			}
		})
	}
}

// TLS setup replaces the SDK transport, which must keep recording answers.
func TestConfiguredTLSKeepsRecordingAnswers(t *testing.T) {
	savedURL := flag.URL
	flag.URL = "https://forge.example"
	t.Cleanup(func() { flag.URL = savedURL })
	configure(t, TLSSettings{CAFile: writeFile(t, "ca.pem", newTestCA(t, "forge CA").pem)})
	if _, ok := sdkHTTPClient.Transport.(*answerTransport); !ok {
		t.Fatalf("SDK transport after ConfigureTLS = %T, want *answerTransport", sdkHTTPClient.Transport)
	}
}

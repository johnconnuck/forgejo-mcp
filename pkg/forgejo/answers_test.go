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

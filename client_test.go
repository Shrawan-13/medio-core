package ytmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchContinuationWireFormat(t *testing.T) {
	var gotURL string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Write([]byte(`{"continuationContents":{"musicShelfContinuation":{"contents":[],"continuations":[{"nextContinuationData":{"continuation":"NEXT2","clickTrackingParams":"ITCT2"}}]}},"header":{"musicHeaderRenderer":{"header":{"chipCloudRenderer":{"chips":[]}}}}}`))
	}))
	defer srv.Close()
	c := NewClient(Config{BaseURL: srv.URL + "/youtubei/v1", DisableBootstrap: true})
	sp, err := c.SearchContinuation(context.Background(), "TOKEN123", "ITCT1")
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"ctoken=TOKEN123", "continuation=TOKEN123", "type=next", "itct=ITCT1"} {
		if !strings.Contains(gotURL, frag) {
			t.Errorf("url missing %q: %s", frag, gotURL)
		}
	}
	if _, has := gotBody["continuation"]; has {
		t.Error("query-style continuation must not also put token in body")
	}
	if ctxv, ok := gotBody["context"]; !ok || ctxv == nil {
		t.Error("body missing context")
	}
	if sp.Continuation != "NEXT2" {
		t.Errorf("parsed continuation=%q want NEXT2", sp.Continuation)
	}
	if sp.ContinuationItct != "ITCT2" {
		t.Errorf("parsed itct=%q want ITCT2", sp.ContinuationItct)
	}
}

func TestRetryOn500(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(500)
			fmt.Fprint(w, `{"error":{"code":500,"message":"boom","status":"INTERNAL"}}`)
			return
		}
		fmt.Fprint(w, `{"contents":{"sectionListRenderer":{"contents":[]}}}`)
	}))
	defer srv.Close()
	c := NewClient(Config{BaseURL: srv.URL + "/youtubei/v1", DisableBootstrap: true})
	if _, err := c.Browse(context.Background(), "FEmusic_home", ""); err != nil {
		t.Fatalf("browse: %v", err)
	}
	if calls != 2 {
		t.Fatalf("want 2 calls after retry, got %d", calls)
	}
}

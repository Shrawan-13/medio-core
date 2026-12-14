package ytmusic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func stubServer(t *testing.T) *Session {
	t.Helper()
	payload := map[string]any{
		"contents": map[string]any{
			"singleColumnBrowseResultsRenderer": map[string]any{
				"tabs": []any{map[string]any{
					"tabRenderer": map[string]any{
						"content": map[string]any{
							"sectionListRenderer": map[string]any{
								"contents": []any{map[string]any{
									"musicCarouselShelfRenderer": map[string]any{
										"header": map[string]any{
											"musicCarouselShelfBasicHeaderRenderer": map[string]any{
												"title": map[string]any{"runs": []any{map[string]any{"text": "Mixes"}}},
											},
										},
										"contents": []any{map[string]any{
											"musicTwoRowItemRenderer": map[string]any{
												"title":    map[string]any{"runs": []any{map[string]any{"text": "Song A"}}},
												"subtitle": map[string]any{"runs": []any{map[string]any{"text": "Artist"}}},
												"thumbnailRenderer": map[string]any{
													"musicThumbnailRenderer": map[string]any{
														"thumbnail": map[string]any{"thumbnails": []any{map[string]any{"url": "https://example.com/a.jpg", "width": 60, "height": 60}}},
													},
												},
												"navigationEndpoint": map[string]any{"watchEndpoint": map[string]any{"videoId": "abcDEF12345"}},
											},
										}},
									},
								}},
							},
						},
					},
				}},
			},
		},
	}
	body, _ := json.Marshal(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return newSessionForTest(srv.URL + "/youtubei/v1")
}

func TestSessionHomeJSON(t *testing.T) {
	s := stubServer(t)
	out, err := s.Home("")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if _, ok := m["Sections"]; !ok {
		t.Fatalf("missing Sections in %s", out[:min(200, len(out))])
	}
	// Top-level Raw stripped, item Raw retained.
	if _, has := m["Raw"]; has {
		t.Error("top-level Raw should be stripped for Android payloads")
	}
	if !strings.Contains(out, "Song A") {
		t.Error("expected Song A in JSON")
	}
}

func TestSessionAuthLifecycle(t *testing.T) {
	s := stubServer(t)
	if s.LoggedIn() {
		t.Fatal("anonymous session must not be logged in")
	}
	if err := s.SetCookieHeader("SID=only"); err == nil {
		t.Fatal("SID-only header should be rejected")
	}
	if err := s.SetCookieHeader("SAPISID=xyz; SID=abc"); err != nil {
		t.Fatalf("SAPISID header rejected: %v", err)
	}
	if !s.LoggedIn() {
		t.Fatal("should be logged in after SetCookieHeader")
	}
	s.Logout()
	if s.LoggedIn() {
		t.Fatal("logout should clear auth")
	}
}

func TestSessionHelpers(t *testing.T) {
	if got := NormalizeEpisodeID("dQw4w9WgXcQ"); got != "MPEDdQw4w9WgXcQ" {
		t.Errorf("NormalizeEpisodeID=%q", got)
	}
	if got := DiscographyID("UCabc"); got != "MPADUCabc" {
		t.Errorf("DiscographyID=%q", got)
	}
	if got := NormalizePlaylistID("VLLM"); got != "VLLM" {
		t.Errorf("NormalizePlaylistID VLLM=%q", got)
	}
}

func TestStripTopRawDepth(t *testing.T) {
	in := map[string]any{"Raw": 1, "Page": map[string]any{"Raw": 2, "Items": []any{map[string]any{"Raw": 3, "Title": "x"}}}}
	out := stripTopRaw(in, 0).(map[string]any)
	if _, has := out["Raw"]; has {
		t.Error("depth0 Raw kept")
	}
	inner := out["Page"].(map[string]any)
	if _, has := inner["Raw"]; has {
		t.Error("depth1 (Page) Raw kept")
	}
	items := inner["Items"].([]any)
	if _, has := items[0].(map[string]any)["Raw"]; !has {
		t.Error("item-level Raw wrongly stripped (lossless requirement)")
	}
}

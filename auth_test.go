package ytmusic

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sha1hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestCookieAuthMultiHash(t *testing.T) {
	ts := int64(1700000000)
	a := &CookieAuth{CookieHeader: "SAPISID=aaa; __Secure-1PAPISID=bbb; __Secure-3PAPISID=ccc; SID=zzz"}
	got, ok := a.Authorization(originYTM, ts)
	if !ok {
		t.Fatal("expected Authorization")
	}
	want := strings.Join([]string{
		"SAPISIDHASH " + fmt.Sprintf("%d_%s", ts, sha1hex(fmt.Sprintf("%d aaa %s", ts, originYTM))),
		"SAPISID1PHASH " + fmt.Sprintf("%d_%s", ts, sha1hex(fmt.Sprintf("%d bbb %s", ts, originYTM))),
		"SAPISID3PHASH " + fmt.Sprintf("%d_%s", ts, sha1hex(fmt.Sprintf("%d ccc %s", ts, originYTM))),
	}, " ")
	if got != want {
		t.Fatalf("hash mismatch:\n got %s\nwant %s", got, want)
	}
	if !a.LoggedIn() {
		t.Fatal("LoggedIn should be true")
	}
}

func TestCookieAuthSingleHashAndAnonymous(t *testing.T) {
	a := &CookieAuth{CookieHeader: "SAPISID=only"}
	got, ok := a.Authorization(originYTM, 42)
	if !ok || !strings.HasPrefix(got, "SAPISIDHASH 42_") || strings.Contains(got, "1PHASH") {
		t.Fatalf("single hash wrong: %q %v", got, ok)
	}
	anon := &CookieAuth{CookieHeader: "SID=x"}
	if anon.LoggedIn() {
		t.Fatal("SID-only cookies must not count as logged in")
	}
	if _, ok := anon.Authorization(originYTM, 1); ok {
		t.Fatal("SID-only must produce no Authorization")
	}
}

func TestParseCookiesFile(t *testing.T) {
	text := "# Netscape HTTP Cookie File\n" +
		".youtube.com\tTRUE\t/\tTRUE\t1893456000\tSAPISID\tval1\n" +
		"#HttpOnly_.youtube.com\tTRUE\t/\tTRUE\t1893456000\t__Secure-3PAPISID\tval3\n" +
		".google.com\tTRUE\t/\tFALSE\t1893456000\tSID\tvalS\n"
	a, err := ParseCookiesFile(text)
	if err != nil {
		t.Fatal(err)
	}
	if !a.LoggedIn() {
		t.Fatal("cookies.txt with SAPISID should be logged in")
	}
	if !strings.Contains(a.CookieHeader, "SAPISID=val1") || !strings.Contains(a.CookieHeader, "__Secure-3PAPISID=val3") {
		t.Fatalf("parsed header: %s", a.CookieHeader)
	}
	if _, err := ParseCookiesFile("# only comments\n"); err == nil {
		t.Fatal("empty cookies file should error")
	}
}

func TestTokenRefreshOn401(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"code":401,"message":"Login required","status":"UNAUTHENTICATED"}}`)
			return
		}
		fmt.Fprint(w, `{"contents":{"sectionListRenderer":{"contents":[]}}}`)
	}))
	defer srv.Close()
	ta := &TokenAuth{AccessToken: "stale", Refresh: func(_ context.Context) (string, error) {
		return "good-token", nil
	}}
	c := NewClient(Config{
		BaseURL: srv.URL, Auth: ta,
		DisableBootstrap: true,
		Client:           ClientConfig{Version: "test"},
	})
	if !c.LoggedIn() {
		t.Fatal("token auth should count as logged in")
	}
	_, err := c.Browse(context.Background(), "FEmusic_home", "")
	if err != nil {
		t.Fatalf("browse after refresh: %v (calls=%d)", err, calls)
	}
	if calls != 2 {
		t.Fatalf("want 2 calls (401 + refreshed retry), got %d", calls)
	}
	if ta.AccessToken != "good-token" {
		t.Fatalf("token not updated: %q", ta.AccessToken)
	}
}

func TestRequireAuthAnonymous(t *testing.T) {
	c := NewClient(Config{DisableBootstrap: true})
	if c.LoggedIn() {
		t.Fatal("anonymous client must not report logged in")
	}
	err := c.RequireAuth()
	if !IsAuth(err) {
		t.Fatalf("want auth error, got %v", err)
	}
	if _, err := c.LikedSongs(context.Background()); !IsAuth(err) {
		t.Fatalf("library call anonymous: want auth error, got %v", err)
	}
}

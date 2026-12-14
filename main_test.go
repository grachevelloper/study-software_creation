package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const testSecret = "test-secret-with-at-least-thirty-two-bytes"

func testApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a dedicated PostgreSQL database to run integration tests")
	}
	if !strings.Contains(dsn, "test") {
		t.Fatal("TEST_DATABASE_URL must name a dedicated test database")
	}
	a, err := newApp(Config{DatabaseURL: dsn, JWTSecret: testSecret, AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec(`TRUNCATE auth.users CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(a)
	t.Cleanup(func() { s.Close(); _ = a.Close() })
	return a, s
}
func request(t *testing.T, s *httptest.Server, method, path string, body any, token string, want int) map[string]any {
	t.Helper()
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		input = bytes.NewReader(data)
	}
	r, err := http.NewRequest(method, s.URL+path, input)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, res.StatusCode, want, data)
	}
	if len(data) == 0 {
		return nil
	}
	var out map[string]any
	if err = json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func account(t *testing.T, s *httptest.Server, login string) (string, string, map[string]any) {
	t.Helper()
	body := map[string]any{"login": login, "password": "correct-password", "displayName": login + " Name"}
	u := request(t, s, "POST", "/api/auth/register", body, "", 201)
	session := request(t, s, "POST", "/api/auth/login", map[string]any{"login": login, "password": "correct-password"}, "", 200)
	return u["id"].(string), session["accessToken"].(string), session
}
func create(t *testing.T, s *httptest.Server, token string) map[string]any {
	t.Helper()
	return request(t, s, "POST", "/api/notes", map[string]any{"title": "Initial", "markdown": "# Hello", "lifetimeDays": 7}, token, 201)
}
func updateBody(rev any, text string) map[string]any {
	return map[string]any{"expectedRevision": rev, "markdown": text}
}

func TestAuthProfilesSessions(t *testing.T) {
	_, s := testApp(t)
	request(t, s, "GET", "/api/users/me", nil, "", 401)
	for _, body := range []any{nil, []string{"bad"}, map[string]any{"login": "x", "password": "12345678"}, map[string]any{"login": "alice", "password": "short"}, map[string]any{"login": "alice", "password": "12345678", "displayName": strings.Repeat("a", 81)}} {
		want := 422
		if body == nil {
			want = 400
		}
		if _, ok := body.([]string); ok {
			want = 400
		}
		request(t, s, "POST", "/api/auth/register", body, "", want)
	}
	id, token, session := account(t, s, "Alice")
	request(t, s, "POST", "/api/auth/register", map[string]any{"login": "ALICE", "password": "12345678"}, "", 409)
	request(t, s, "POST", "/api/auth/login", map[string]any{"login": "alice", "password": "bad"}, "", 401)
	request(t, s, "POST", "/api/auth/login", map[string]any{"login": "missing", "password": "bad"}, "", 401)
	request(t, s, "POST", "/api/auth/login", map[string]any{"login": "alice", "password": strings.Repeat("x", 257)}, "", 401)
	u := request(t, s, "GET", "/api/users/me", nil, token, 200)
	if u["id"] != id || u["login"] != "alice" {
		t.Fatal(u)
	}
	request(t, s, "PATCH", "/api/users/me", map[string]any{"displayName": ""}, token, 422)
	u = request(t, s, "PATCH", "/api/users/me", map[string]any{"displayName": "Updated name"}, token, 200)
	if u["displayName"] != "Updated name" {
		t.Fatal(u)
	}
	request(t, s, "PATCH", "/api/users/me", map[string]any{"id": "spoof"}, token, 400)
	request(t, s, "POST", "/api/auth/refresh", map[string]any{"refreshToken": "wrong"}, "", 401)
	renew := request(t, s, "POST", "/api/auth/refresh", map[string]any{"refreshToken": session["refreshToken"]}, "", 200)
	request(t, s, "GET", "/api/users/me", nil, token, 401)
	request(t, s, "POST", "/api/auth/refresh", map[string]any{"refreshToken": session["refreshToken"]}, "", 401)
	token = renew["accessToken"].(string)
	request(t, s, "POST", "/api/auth/logout", nil, token, 204)
	request(t, s, "GET", "/api/users/me", nil, token, 401)
	request(t, s, "POST", "/api/auth/refresh", map[string]any{"refreshToken": renew["refreshToken"]}, "", 401)
}

func TestNoteRolesAuditAndDeletion(t *testing.T) {
	a, s := testApp(t)
	ownerID, owner, _ := account(t, s, "owner")
	editorID, editor, _ := account(t, s, "editor")
	_, other, _ := account(t, s, "other")
	request(t, s, "POST", "/api/notes", map[string]any{"title": "denied", "lifetimeDays": 7}, "", 401)
	for _, days := range []int{0, 1, 6, 8, 31, 91} {
		request(t, s, "POST", "/api/notes", map[string]any{"title": "bad", "lifetimeDays": days}, owner, 400)
	}
	request(t, s, "POST", "/api/notes", map[string]any{"title": " ", "lifetimeDays": 30}, owner, 422)
	request(t, s, "POST", "/api/notes", map[string]any{"title": "too long", "markdown": strings.Repeat("я", 524289), "lifetimeDays": 30}, owner, 413)
	for _, days := range []int{30, 90} {
		n := request(t, s, "POST", "/api/notes", map[string]any{"title": "Lifetime", "lifetimeDays": days}, owner, 201)
		start, _ := time.Parse(time.RFC3339Nano, n["createdAt"].(string))
		end, _ := time.Parse(time.RFC3339Nano, n["expiredAt"].(string))
		if end.Sub(start) != time.Duration(days)*24*time.Hour {
			t.Fatal(n)
		}
	}
	n := create(t, s, owner)
	id := n["id"].(string)
	base := "/api/notes/" + id
	pub := request(t, s, "GET", base, nil, "", 200)
	if pub["role"] != "READER" {
		t.Fatal(pub)
	}
	request(t, s, "PUT", base, updateBody(1, "denied"), "", 401)
	request(t, s, "PUT", base, updateBody(1, "denied"), other, 403)
	request(t, s, "GET", base+"/versions", nil, editor, 403)
	request(t, s, "POST", base+"/editors", map[string]any{"login": "editor"}, editor, 403)
	request(t, s, "POST", base+"/editors", map[string]any{"login": "missing"}, owner, 404)
	request(t, s, "POST", base+"/editors", map[string]any{"login": "owner"}, owner, 422)
	request(t, s, "POST", base+"/editors", map[string]any{"login": "editor"}, owner, 201)
	request(t, s, "POST", base+"/editors", map[string]any{"login": "editor"}, owner, 201)
	list := request(t, s, "GET", base+"/editors", nil, owner, 200)
	if len(list["items"].([]any)) != 1 {
		t.Fatal(list)
	}
	list = request(t, s, "GET", "/api/notes", nil, editor, 200)
	if len(list["items"].([]any)) != 1 {
		t.Fatal(list)
	}
	n = request(t, s, "GET", base, nil, editor, 200)
	if n["role"] != "EDITOR" {
		t.Fatal(n)
	}
	n = request(t, s, "PUT", base, updateBody(1, "editor change"), editor, 200)
	if n["updatedByUserId"] != editorID || n["revision"] != float64(2) {
		t.Fatal(n)
	}
	request(t, s, "PUT", base, updateBody(1, "stale"), owner, 409)
	request(t, s, "PUT", base, map[string]any{"expectedRevision": 2, "title": " "}, owner, 422)
	request(t, s, "PUT", base, map[string]any{"expectedRevision": 2, "markdown": strings.Repeat("x", maxMarkdown+1)}, owner, 413)
	request(t, s, "PUT", base, map[string]any{"expectedRevision": 2, "expiredAt": "2099-01-01"}, owner, 400)
	n = request(t, s, "PUT", base, updateBody(2, "editor change"), owner, 200)
	if n["revision"] != float64(2) {
		t.Fatal("unchanged save created revision")
	}
	request(t, s, "DELETE", base, map[string]any{"confirm": true}, editor, 403)
	request(t, s, "DELETE", base+"/editors/"+editorID, nil, owner, 204)
	request(t, s, "PUT", base, updateBody(2, "denied"), editor, 403)
	request(t, s, "GET", base, nil, owner, 200)
	request(t, s, "DELETE", base, map[string]any{"confirm": false}, owner, 422)
	request(t, s, "DELETE", base, map[string]any{"confirm": true}, owner, 204)
	request(t, s, "GET", base, nil, "", 404)
	var count int
	if err := a.db.QueryRow(`SELECT count(*) FROM versions WHERE note_id=$1`, id).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if ownerID == editorID {
		t.Fatal("ids collide")
	}
}

func TestHistorySessionsRestoreAndExpiry(t *testing.T) {
	a, s := testApp(t)
	ownerID, token, _ := account(t, s, "owner")
	n := create(t, s, token)
	id := n["id"].(string)
	base := "/api/notes/" + id
	h := request(t, s, "GET", base+"/versions", nil, token, 200)
	initial := h["items"].([]any)[0].(map[string]any)
	request(t, s, "PUT", base, updateBody(1, "first session"), token, 200)
	request(t, s, "PUT", base, updateBody(2, "same session"), token, 200)
	h = request(t, s, "GET", base+"/versions", nil, token, 200)
	if len(h["items"].([]any)) != 1 {
		t.Fatal("autosave flooded history")
	}
	if _, err := a.db.Exec(`UPDATE notes SET last_edited_at=now()-interval '11 minutes' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	request(t, s, "PUT", base, updateBody(3, "new session"), token, 200)
	h = request(t, s, "GET", base+"/versions", nil, token, 200)
	if len(h["items"].([]any)) != 2 {
		t.Fatal(h)
	}
	restore := base + "/versions/" + initial["id"].(string) + "/restore"
	request(t, s, "POST", restore, map[string]any{"expectedRevision": 3}, token, 409)
	request(t, s, "POST", base+"/versions/missing/restore", map[string]any{"expectedRevision": 4}, token, 404)
	n = request(t, s, "POST", restore, map[string]any{"expectedRevision": 4}, token, 200)
	if n["markdown"] != "# Hello" || n["updatedByUserId"] != ownerID || n["revision"] != float64(5) {
		t.Fatal(n)
	}
	h = request(t, s, "GET", base+"/versions", nil, token, 200)
	if len(h["items"].([]any)) != 4 {
		t.Fatal(h)
	}
	if _, err := a.db.Exec(`UPDATE notes SET expired_at=now()-interval '1 second' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	for _, op := range []struct {
		method, path string
		body         any
	}{{"GET", base, nil}, {"PUT", base, updateBody(5, "expired")}, {"DELETE", base, map[string]any{"confirm": true}}, {"GET", base + "/versions", nil}, {"POST", restore, map[string]any{"expectedRevision": 5}}, {"POST", base + "/editors", map[string]any{"login": "x"}}, {"GET", base + "/tokens", nil}} {
		request(t, s, op.method, op.path, op.body, token, 410)
	}
	if _, err := a.db.Exec(`UPDATE notes SET expired_at=now()-interval '25 hours' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := a.cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	request(t, s, "GET", base, nil, "", 404)
}

func TestShareLinksRequireAuthAndCanBeRevoked(t *testing.T) {
	a, s := testApp(t)
	a.db.SetMaxOpenConns(1)
	s.Client().Timeout = 5 * time.Second
	_, owner, _ := account(t, s, "owner")
	writerID, writer, _ := account(t, s, "writer")
	n := create(t, s, owner)
	base := "/api/notes/" + n["id"].(string)
	request(t, s, "HEAD", base, nil, "", 200)
	request(t, s, "POST", base+"/tokens", map[string]any{"type": "BAD"}, owner, 422)
	request(t, s, "POST", base+"/tokens", map[string]any{"type": "READ", "expiresInMinutes": 0}, owner, 422)
	read := request(t, s, "POST", base+"/tokens", map[string]any{"type": "READ", "expiresInMinutes": 60}, owner, 201)
	readPath := "/api/notes/shared/" + read["token"].(string)
	request(t, s, "GET", readPath, nil, "", 200)
	request(t, s, "HEAD", readPath, nil, "", 200)
	request(t, s, "PUT", readPath, updateBody(1, "denied"), writer, 403)
	write := request(t, s, "POST", base+"/tokens", map[string]any{"type": "WRITE"}, owner, 201)
	writePath := "/api/notes/shared/" + write["token"].(string)
	request(t, s, "PUT", writePath, updateBody(1, "anonymous"), "", 401)
	guest := request(t, s, "GET", writePath, nil, "", 200)
	if guest["role"] != "READER" {
		t.Fatal(guest)
	}
	logged := request(t, s, "GET", writePath, nil, writer, 200)
	if logged["role"] != "EDITOR" {
		t.Fatal(logged)
	}
	n = request(t, s, "PUT", writePath, updateBody(1, "linked edit"), writer, 200)
	if n["updatedByUserId"] != writerID {
		t.Fatal(n)
	}
	request(t, s, "PUT", writePath, updateBody(1, "stale"), writer, 409)
	request(t, s, "DELETE", base+"/tokens/"+write["id"].(string), nil, owner, 204)
	request(t, s, "GET", writePath, nil, "", 401)
	if _, err := a.db.Exec(`UPDATE share_tokens SET expires_at=now()-interval '1 second' WHERE id=$1`, read["id"]); err != nil {
		t.Fatal(err)
	}
	request(t, s, "GET", readPath, nil, "", 401)
	request(t, s, "GET", "/api/notes/shared/unknown", nil, "", 401)
}

func TestConcurrentWritesAndRefresh(t *testing.T) {
	_, s := testApp(t)
	_, token, session := account(t, s, "owner")
	n := create(t, s, token)
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(updateBody(1, fmt.Sprintf("edit %d", i)))
			r, _ := http.NewRequest("PUT", s.URL+"/api/notes/"+n["id"].(string), bytes.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+token)
			res, err := s.Client().Do(r)
			if err != nil {
				statuses <- 0
				return
			}
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			statuses <- res.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	statuses = make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, _ := json.Marshal(map[string]any{"refreshToken": session["refreshToken"]})
			res, err := s.Client().Post(s.URL+"/api/auth/refresh", "application/json", bytes.NewReader(data))
			if err != nil {
				statuses <- 0
				return
			}
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			if res.StatusCode == http.StatusUnauthorized && len(res.Cookies()) != 0 {
				t.Error("rejected refresh must not replace cookies from another response")
			}
			statuses <- res.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)
	counts = map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[401] != 1 {
		t.Fatal(counts)
	}
}

func TestCookiesAccountDeletionAndHealth(t *testing.T) {
	a, s := testApp(t)
	_, token, _ := account(t, s, "owner")
	n := create(t, s, token)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	res, err := client.Post(s.URL+"/api/auth/login", "application/json", strings.NewReader(`{"login":"owner","password":"correct-password"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	for _, c := range res.Cookies() {
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Fatal(c)
		}
	}
	res, err = client.Get(s.URL + "/api/users/me")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	res, err = client.Post(s.URL+"/api/auth/refresh", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	refreshCookie := ""
	for _, cookie := range res.Cookies() {
		if cookie.Name == "refresh_token" {
			refreshCookie = cookie.Value
		}
	}
	if refreshCookie == "" {
		t.Fatal("refresh cookie missing")
	}
	jar.SetCookies(res.Request.URL, []*http.Cookie{{Name: "access_token", Path: "/", MaxAge: -1}})
	res, err = client.Post(s.URL+"/api/auth/logout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent || len(jar.Cookies(res.Request.URL)) != 0 {
		t.Fatalf("logout without access cookie: got %d or cookies remain", res.StatusCode)
	}
	refreshBody, err := json.Marshal(map[string]string{"refreshToken": refreshCookie})
	if err != nil {
		t.Fatal(err)
	}
	res, err = s.Client().Post(s.URL+"/api/auth/refresh", "application/json", bytes.NewReader(refreshBody))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("logged out refresh token: got %d", res.StatusCode)
	}
	request(t, s, "DELETE", "/api/users/me", map[string]any{"confirm": false, "password": "correct-password"}, token, 422)
	request(t, s, "DELETE", "/api/users/me", map[string]any{"confirm": true, "password": "wrong"}, token, 401)
	request(t, s, "DELETE", "/api/users/me", map[string]any{"confirm": true, "password": "correct-password"}, token, 204)
	request(t, s, "GET", "/api/users/me", nil, token, 401)
	request(t, s, "GET", "/api/notes/"+n["id"].(string), nil, "", 404)
	for _, path := range []string{"/health/live", "/health/ready", "/healthz"} {
		request(t, s, "GET", path, nil, "", 200)
	}
	res, err = s.Client().Get(s.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(data), "markdown_notes_http_requests_total") {
		t.Fatal(string(data))
	}
	_ = a.Close()
	request(t, s, "GET", "/healthz", nil, "", 503)
}

func TestGatewaySecurityValidationAndStatic(t *testing.T) {
	_, s := testApp(t)
	for _, body := range []string{" ", "null", "[]", "{} {}", "{broken", "{\"unknown\":true}"} {
		r, err := s.Client().Post(s.URL+"/api/auth/login", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != 400 {
			t.Fatalf("%s: %d", body, r.StatusCode)
		}
	}
	r, _ := http.NewRequest("POST", s.URL+"/api/auth/login", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://evil.invalid")
	res, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal(res.StatusCode)
	}
	if res.Header.Get("X-Request-ID") == "" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "object-src 'none'") {
		t.Fatal(res.Header)
	}
	request(t, s, "GET", "/api/missing", nil, "", 404)
	dir := t.TempDir()
	if err = os.WriteFile(dir+"/index.html", []byte("<html>React application</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(dir+"/assets", 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dir+"/assets/app.js", []byte("// app"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FRONTEND_DIR", dir)
	for _, path := range []string{"/", "/notes/uuid", "/assets/app.js"} {
		res, err = s.Client().Get(s.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(path, res.StatusCode)
		}
	}
	res, err = s.Client().Get(s.URL + "/assets/missing.js")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatal(res.StatusCode)
	}
}

func TestCryptoConfigAndRateLimit(t *testing.T) {
	if _, err := newApp(Config{JWTSecret: "short"}); err == nil {
		t.Fatal("short secret allowed")
	}
	if _, err := newApp(Config{JWTSecret: testSecret}); err == nil {
		t.Fatal("missing database allowed")
	}
	if verifyPassword("password", "broken") || verifyPassword("password", "x.y") {
		t.Fatal("invalid hash accepted")
	}
	hash, err := hashPassword("password")
	if err != nil || !verifyPassword("password", hash) || verifyPassword("wrong", hash) {
		t.Fatal(err)
	}
	a := &App{cfg: Config{JWTSecret: testSecret, RateLimit: 1, TrustProxy: true}, limits: map[string]bucket{}}
	good := a.signAccess(claims{"user", "session", time.Now().Add(time.Minute).Unix()})
	if _, err = a.decodeAccess(good); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", "a.b.c", good + "x", a.signAccess(claims{"user", "session", 0})} {
		if _, err = a.decodeAccess(token); err == nil {
			t.Fatal("invalid token accepted")
		}
	}
	r := httptest.NewRequest("PUT", "/api/notes", nil)
	r.Header.Set("X-Real-IP", "127.0.0.2")
	if a.rateLimited(r) || !a.rateLimited(r) {
		t.Fatal("rate limit failed")
	}
	a.limits["old"] = bucket{1, time.Now().Add(-time.Minute)}
	_ = a.rateLimited(r)
	if _, exists := a.limits["old"]; exists {
		t.Fatal("expired bucket retained")
	}
	t.Setenv("ACCESS_TTL_SECONDS", "bad")
	t.Setenv("JWT_SECRET", testSecret)
	if defaultConfig().AccessTTL != 15*time.Minute {
		t.Fatal("bad config fallback")
	}
	if envString("UNSET_MARKDOWN_TEST", "fallback") != "fallback" {
		t.Fatal("env fallback")
	}
}

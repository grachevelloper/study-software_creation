package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var baseURL = "http://127.0.0.1:8080"

func request(method, path string, body any, token string, expected ...int) map[string]any {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		panic(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		panic(err)
	}
	valid := false
	for _, status := range expected {
		valid = valid || res.StatusCode == status
	}
	if !valid {
		panic(fmt.Sprintf("%s %s: HTTP %d: %s", method, path, res.StatusCode, raw))
	}
	if len(raw) == 0 {
		return nil
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		panic(err)
	}
	return result
}

func main() {
	if len(os.Args) > 1 {
		baseURL = strings.TrimRight(os.Args[1], "/")
	}
	fmt.Println("1/12 health", request("GET", "/healthz", nil, "", 200))
	credentials := map[string]any{"login": fmt.Sprintf("smoke%d", time.Now().UnixMilli()), "password": "smoke-password"}
	user := request("POST", "/api/v1/auth/register", credentials, "", 201)
	fmt.Println("2/12 register", user["id"])
	session := request("POST", "/api/v1/auth/login", credentials, "", 200)
	fmt.Println("3/12 login", session["expiresAt"])
	note := request("POST", "/api/v1/notes", map[string]any{"title": "Smoke test", "markdown": "# Deployment works", "lifetimeDays": 7}, session["accessToken"].(string), 201)
	fmt.Println("4/12 note", note["id"])
	share := request("POST", fmt.Sprintf("/api/v1/notes/%s/tokens", note["id"]), map[string]any{"type": "READ", "expiresInMinutes": 5}, session["accessToken"].(string), 201)
	fmt.Println("5/12 share", share["type"])
	public := request("GET", "/api/v1/notes/shared/"+share["token"].(string), nil, "", 200)
	fmt.Println("6/12 public read", public["title"])
	request("PATCH", "/api/v1/notes/shared/"+share["token"].(string), map[string]any{"markdown": "forbidden", "revision": 1}, "", 403)
	fmt.Println("7/12 READ token write rejected with 403")
	base := fmt.Sprintf("/api/v1/notes/%s", note["id"])
	access := session["accessToken"].(string)
	write := request("POST", base+"/tokens", map[string]any{"type": "WRITE"}, access, 201)
	writePath := "/api/v1/notes/shared/" + write["token"].(string)
	request("PUT", writePath, map[string]any{"expectedRevision": 1, "markdown": "anonymous"}, "", 401)
	request("PUT", writePath, map[string]any{"expectedRevision": 1, "markdown": "# Authenticated edit"}, access, 200)
	fmt.Println("8/12 WRITE link requires authentication and records an edit")
	request("PUT", base, map[string]any{"expectedRevision": 1, "markdown": "stale"}, access, 409)
	fmt.Println("9/12 stale revision rejected with 409")
	versions := request("GET", base+"/versions", nil, access, 200)
	version := versions["items"].([]any)[0].(map[string]any)
	request("POST", base+"/versions/"+version["id"].(string)+"/restore", map[string]any{"expectedRevision": 2}, access, 200)
	fmt.Println("10/12 history restored")
	request("DELETE", base, map[string]any{"confirm": true}, access, 204)
	request("GET", base, nil, "", 404)
	fmt.Println("11/12 deleted note is inaccessible")
	request("DELETE", "/api/v1/users/me", map[string]any{"confirm": true, "password": "smoke-password"}, access, 204)
	request("GET", "/api/v1/users/me", nil, access, 401)
	fmt.Println("12/12 test account removed and session revoked")
	fmt.Println("SMOKE TEST PASSED")
}

package main

import (
	"strings"
	"testing"
)

func TestAnalyticsConsentPrivacyAndFeedback(t *testing.T) {
	a, s := testApp(t)
	a.cfg.AdminLogins = "manager"
	_, owner, _ := account(t, s, "owner")
	_, other, _ := account(t, s, "other")
	_, manager, _ := account(t, s, "manager")
	event := map[string]any{"id": randomID(), "sessionId": randomID(), "name": "page_view", "page": "editor", "device": "desktop", "durationSeconds": 0}
	request(t, s, "POST", "/api/insights/events", event, "", 401)
	request(t, s, "POST", "/api/insights/events", event, owner, 403)
	request(t, s, "PATCH", "/api/insights/consent", map[string]any{"enabled": true}, owner, 204)
	request(t, s, "POST", "/api/insights/events", event, owner, 204)
	request(t, s, "POST", "/api/insights/events", event, owner, 204)
	event["id"] = randomID()
	event["name"] = "session_heartbeat"
	event["durationSeconds"] = 30
	request(t, s, "POST", "/api/insights/events", event, owner, 204)
	event["durationSeconds"] = 10000
	request(t, s, "POST", "/api/insights/events", event, owner, 422)
	request(t, s, "POST", "/api/insights/events", map[string]any{"userId": "spoof"}, owner, 400)
	result := request(t, s, "GET", "/api/insights/me", nil, owner, 200)
	summary := result["summary"].(map[string]any)
	if summary["events"] != float64(2) || summary["sessions"] != float64(1) || summary["activeSeconds"] != float64(30) {
		t.Fatal(result)
	}
	result = request(t, s, "GET", "/api/insights/me", nil, other, 200)
	if result["summary"].(map[string]any)["events"] != float64(0) {
		t.Fatal("another user's data leaked")
	}
	request(t, s, "GET", "/api/insights/me?scope=all", nil, owner, 403)
	f := request(t, s, "POST", "/api/feedback", map[string]any{"category": "ux", "page": "editor", "message": "Добавить понятный экспорт черновика", "rating": 4}, owner, 201)
	request(t, s, "POST", "/api/feedback", map[string]any{"category": "ux", "page": "editor", "message": "bad", "rating": 0}, owner, 422)
	request(t, s, "POST", "/api/feedback", map[string]any{"category": "ux", "page": "editor", "message": strings.Repeat("a", 2001), "rating": 5}, owner, 422)
	base := "/api/feedback/" + f["id"].(string)
	request(t, s, "PATCH", base, map[string]any{"status": "planned", "response": "Добавлено в план улучшений"}, other, 403)
	request(t, s, "PATCH", base, map[string]any{"status": "invalid"}, manager, 422)
	request(t, s, "PATCH", "/api/feedback/missing", map[string]any{"status": "planned"}, manager, 404)
	request(t, s, "PATCH", base, map[string]any{"status": "planned", "response": "Добавлено в план улучшений"}, manager, 200)
	result = request(t, s, "GET", "/api/insights/me?scope=all", nil, manager, 200)
	if len(result["feedback"].([]any)) != 1 {
		t.Fatal(result)
	}
	request(t, s, "PATCH", "/api/insights/consent", map[string]any{"enabled": false}, owner, 204)
	result = request(t, s, "GET", "/api/insights/me", nil, owner, 200)
	if result["summary"].(map[string]any)["events"] != float64(0) {
		t.Fatal("withdrawal did not erase events")
	}
	request(t, s, "DELETE", "/api/users/me", map[string]any{"confirm": true, "password": "correct-password"}, owner, 204)
	var count int
	if err := a.db.QueryRow(`SELECT count(*) FROM product.feedback`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

package main

import (
	"errors"
	"markdown-notes/internal/insights"
	"net/http"
	"strings"
)

func insightsError(err error) error {
	if errors.Is(err, insights.ErrValidation) {
		return fail(422, "Проверьте категорию, оценку и длину сообщения")
	}
	if errors.Is(err, insights.ErrConsent) {
		return fail(403, "Сбор аналитики выключен")
	}
	if errors.Is(err, insights.ErrNotFound) {
		return fail(404, "Обращение не найдено")
	}
	return err
}
func (a *App) isMaintainer(r *http.Request, userID string) (bool, error) {
	var login string
	if err := a.db.QueryRowContext(r.Context(), `SELECT login FROM users WHERE id=$1`, userID).Scan(&login); err != nil {
		return false, err
	}
	for _, allowed := range strings.Split(a.cfg.AdminLogins, ",") {
		if strings.TrimSpace(allowed) != "" && strings.EqualFold(strings.TrimSpace(allowed), login) {
			return true, nil
		}
	}
	return false, nil
}
func (a *App) insightsEndpoint(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	if r.Method == "PATCH" {
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		if err = a.insights.Consent(r.Context(), c.Sub, req.Enabled); err != nil {
			return err
		}
		writeJSON(w, 204, nil)
		return nil
	}
	maintainer, err := a.isMaintainer(r, c.Sub)
	if err != nil {
		return err
	}
	userID := c.Sub
	if r.URL.Query().Get("scope") == "all" {
		if !maintainer {
			return fail(403, "Общая аналитика доступна сопровождающему проекта")
		}
		userID = ""
	}
	summary, err := a.insights.Summary(r.Context(), userID)
	if err != nil {
		return err
	}
	items, err := a.insights.Feedbacks(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"summary": summary, "feedback": items, "maintainer": maintainer})
	return nil
}
func (a *App) recordEvent(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	var e insights.Event
	if err = readJSON(r, &e); err != nil {
		return err
	}
	if err = a.insights.Record(r.Context(), c.Sub, e); err != nil {
		return insightsError(err)
	}
	writeJSON(w, 204, nil)
	return nil
}
func (a *App) feedbackEndpoint(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	if r.Method == "PATCH" {
		allowed, err := a.isMaintainer(r, c.Sub)
		if err != nil {
			return err
		}
		if !allowed {
			return fail(403, "Обрабатывать обращения может только сопровождающий")
		}
		var req struct {
			Status   string `json:"status"`
			Response string `json:"response"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		f, err := a.insights.Triage(r.Context(), r.PathValue("feedback"), req.Status, req.Response)
		if err != nil {
			return insightsError(err)
		}
		writeJSON(w, 200, f)
		return nil
	}
	var req struct {
		Category string `json:"category"`
		Page     string `json:"page"`
		Message  string `json:"message"`
		Rating   int    `json:"rating"`
	}
	if err = readJSON(r, &req); err != nil {
		return err
	}
	f, err := a.insights.Submit(r.Context(), c.Sub, insights.Feedback{ID: randomID(), Category: req.Category, Page: req.Page, Message: req.Message, Rating: req.Rating})
	if err != nil {
		return insightsError(err)
	}
	writeJSON(w, 201, f)
	return nil
}

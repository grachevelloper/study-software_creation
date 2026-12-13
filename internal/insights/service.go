// Package insights separates validated product analytics from HTTP and PostgreSQL.
package insights

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrValidation = errors.New("invalid insights input")
var ErrConsent = errors.New("analytics consent required")
var ErrNotFound = errors.New("feedback not found")

type Event struct {
	ID              string `json:"id"`
	SessionID       string `json:"sessionId"`
	Name            string `json:"name"`
	Page            string `json:"page"`
	Device          string `json:"device"`
	DurationSeconds int    `json:"durationSeconds"`
}
type Feedback struct {
	ID        string    `json:"id"`
	Category  string    `json:"category"`
	Page      string    `json:"page"`
	Message   string    `json:"message"`
	Rating    int       `json:"rating"`
	Status    string    `json:"status"`
	Response  string    `json:"response"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type Summary struct {
	Events             int            `json:"events"`
	Sessions           int            `json:"sessions"`
	ActiveSeconds      int            `json:"activeSeconds"`
	Consent            bool           `json:"consent"`
	ByAction           map[string]int `json:"byAction"`
	ByDevice           map[string]int `json:"byDevice"`
	ByPage             map[string]int `json:"byPage"`
	FeedbackByCategory map[string]int `json:"feedbackByCategory"`
	FeedbackByStatus   map[string]int `json:"feedbackByStatus"`
	AverageRating      float64        `json:"averageRating"`
}

// Repository is an outbound port. SQLRepository is the production adapter.
// Tests inject a fake implementation without a database or HTTP server.
type Repository interface {
	Record(context.Context, string, Event) error
	Consent(context.Context, string, bool) error
	Summary(context.Context, string) (Summary, error)
	Feedbacks(context.Context, string) ([]Feedback, error)
	Submit(context.Context, string, Feedback) (Feedback, error)
	Triage(context.Context, string, string, string) (Feedback, error)
}
type Service struct{ repo Repository }

func New(repo Repository) *Service { return &Service{repo: repo} }
func oneOf(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}
func validPage(page string) bool {
	return oneOf(page, "library", "editor", "shared", "insights", "profile")
}
func (s *Service) Record(ctx context.Context, userID string, e Event) error {
	if len(e.ID) < 16 || len(e.ID) > 64 || len(e.SessionID) < 16 || len(e.SessionID) > 64 || !validPage(e.Page) || !oneOf(e.Device, "desktop", "tablet", "mobile") || !oneOf(e.Name, "page_view", "note_created", "note_saved", "save_conflict", "save_error", "mode_changed", "session_heartbeat") || e.DurationSeconds < 0 || e.DurationSeconds > 60 {
		return ErrValidation
	}
	if e.Name != "session_heartbeat" && e.DurationSeconds != 0 {
		return ErrValidation
	}
	return s.repo.Record(ctx, userID, e)
}
func (s *Service) Consent(ctx context.Context, userID string, enabled bool) error {
	return s.repo.Consent(ctx, userID, enabled)
}
func (s *Service) Summary(ctx context.Context, userID string) (Summary, error) {
	return s.repo.Summary(ctx, userID)
}
func (s *Service) Feedbacks(ctx context.Context, userID string) ([]Feedback, error) {
	return s.repo.Feedbacks(ctx, userID)
}
func (s *Service) Submit(ctx context.Context, userID string, f Feedback) (Feedback, error) {
	f.Message = strings.TrimSpace(f.Message)
	if !oneOf(f.Category, "bug", "feature", "ux", "other") || !validPage(f.Page) || f.Rating < 1 || f.Rating > 5 || utf8.RuneCountInString(f.Message) < 5 || utf8.RuneCountInString(f.Message) > 2000 {
		return Feedback{}, ErrValidation
	}
	f.Status = "new"
	f.Response = ""
	return s.repo.Submit(ctx, userID, f)
}
func (s *Service) Triage(ctx context.Context, id, status, response string) (Feedback, error) {
	if !oneOf(status, "new", "planned", "resolved", "declined") || utf8.RuneCountInString(response) > 1000 {
		return Feedback{}, ErrValidation
	}
	return s.repo.Triage(ctx, id, status, strings.TrimSpace(response))
}

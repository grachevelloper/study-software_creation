package insights

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	event    Event
	feedback Feedback
	enabled  bool
}

func (f *fakeRepository) Record(_ context.Context, _ string, e Event) error { f.event = e; return nil }
func (f *fakeRepository) Consent(_ context.Context, _ string, e bool) error {
	f.enabled = e
	return nil
}
func (f *fakeRepository) Summary(context.Context, string) (Summary, error) {
	return Summary{Events: 3}, nil
}
func (f *fakeRepository) Feedbacks(context.Context, string) ([]Feedback, error) {
	return []Feedback{f.feedback}, nil
}
func (f *fakeRepository) Submit(_ context.Context, _ string, e Feedback) (Feedback, error) {
	f.feedback = e
	return e, nil
}
func (f *fakeRepository) Triage(_ context.Context, _ string, status, response string) (Feedback, error) {
	f.feedback.Status = status
	f.feedback.Response = response
	return f.feedback, nil
}
func TestValidationAndRepositoryPort(t *testing.T) {
	repo := &fakeRepository{}
	s := New(repo)
	ctx := context.Background()
	e := Event{ID: "1234567890123456", SessionID: "abcdefghijklmnop", Name: "page_view", Page: "editor", Device: "mobile"}
	if err := s.Record(ctx, "user", e); err != nil || repo.event.Name != "page_view" {
		t.Fatal(err)
	}
	e.Page = "/notes/private-token"
	if !errors.Is(s.Record(ctx, "user", e), ErrValidation) {
		t.Fatal("raw paths allowed")
	}
	e.Page = "editor"
	e.DurationSeconds = 30
	if !errors.Is(s.Record(ctx, "user", e), ErrValidation) {
		t.Fatal("invalid duration allowed")
	}
	if err := s.Consent(ctx, "user", true); err != nil || !repo.enabled {
		t.Fatal(err)
	}
	summary, err := s.Summary(ctx, "user")
	if err != nil || summary.Events != 3 {
		t.Fatal(err)
	}
	f, err := s.Submit(ctx, "user", Feedback{Category: "ux", Page: "editor", Message: "  Improve exports  ", Rating: 5, Status: "resolved", Response: "spoof"})
	if err != nil || f.Message != "Improve exports" || f.Status != "new" || f.Response != "" {
		t.Fatal(f, err)
	}
	if _, err = s.Submit(ctx, "user", Feedback{Category: "bad"}); !errors.Is(err, ErrValidation) {
		t.Fatal(err)
	}
	if _, err = s.Triage(ctx, "id", "bad", ""); !errors.Is(err, ErrValidation) {
		t.Fatal(err)
	}
	if _, err = s.Triage(ctx, "id", "planned", " next sprint "); err != nil || repo.feedback.Response != "next sprint" {
		t.Fatal(err)
	}
	if list, err := s.Feedbacks(ctx, "user"); err != nil || len(list) != 1 {
		t.Fatal(err)
	}
}

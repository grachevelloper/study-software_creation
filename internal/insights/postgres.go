package insights

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
)

type SQLRepository struct{ DB *sql.DB }

func (r SQLRepository) Record(ctx context.Context, userID string, e Event) error {
	digest := sha256.Sum256([]byte(userID + ":" + e.SessionID))
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var enabled bool
	if err = tx.QueryRowContext(ctx, `SELECT analytics_consent FROM auth.users WHERE id=$1 FOR SHARE`, userID).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return ErrConsent
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO product.events(user_id,client_event_id,session_digest,name,page,device,duration_seconds) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, userID, e.ID, hex.EncodeToString(digest[:]), e.Name, e.Page, e.Device, e.DurationSeconds)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r SQLRepository) Consent(ctx context.Context, userID string, enabled bool) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `UPDATE auth.users SET analytics_consent=$1 WHERE id=$2`, enabled, userID); err != nil {
		return err
	}
	if !enabled {
		if _, err = tx.ExecContext(ctx, `DELETE FROM product.events WHERE user_id=$1`, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func counts(ctx context.Context, db *sql.DB, query, userID string) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var count int
		if err = rows.Scan(&key, &count); err != nil {
			return nil, err
		}
		out[key] = count
	}
	return out, rows.Err()
}
func (r SQLRepository) Summary(ctx context.Context, userID string) (Summary, error) {
	s := Summary{}
	if userID != "" {
		if err := r.DB.QueryRowContext(ctx, `SELECT analytics_consent FROM auth.users WHERE id=$1`, userID).Scan(&s.Consent); err != nil {
			return s, err
		}
	}
	err := r.DB.QueryRowContext(ctx, `SELECT count(*),count(DISTINCT session_digest),COALESCE(sum(duration_seconds),0) FROM product.events WHERE ($1='' OR user_id=$1) AND created_at>=now()-interval '30 days'`, userID).Scan(&s.Events, &s.Sessions, &s.ActiveSeconds)
	if err != nil {
		return s, err
	}
	queries := []struct {
		field *map[string]int
		sql   string
	}{
		{&s.ByAction, `SELECT name,count(*) FROM product.events WHERE ($1='' OR user_id=$1) AND created_at>=now()-interval '30 days' GROUP BY name`},
		{&s.ByDevice, `SELECT device,count(*) FROM product.events WHERE ($1='' OR user_id=$1) AND created_at>=now()-interval '30 days' GROUP BY device`},
		{&s.ByPage, `SELECT page,count(*) FROM product.events WHERE ($1='' OR user_id=$1) AND created_at>=now()-interval '30 days' GROUP BY page`},
		{&s.FeedbackByCategory, `SELECT category,count(*) FROM product.feedback WHERE $1='' OR user_id=$1 GROUP BY category`},
		{&s.FeedbackByStatus, `SELECT status,count(*) FROM product.feedback WHERE $1='' OR user_id=$1 GROUP BY status`},
	}
	for _, q := range queries {
		*q.field, err = counts(ctx, r.DB, q.sql, userID)
		if err != nil {
			return s, err
		}
	}
	err = r.DB.QueryRowContext(ctx, `SELECT COALESCE(avg(rating),0) FROM product.feedback WHERE $1='' OR user_id=$1`, userID).Scan(&s.AverageRating)
	return s, err
}

const feedbackColumns = `id,category,page,message,rating,status,response,created_at,updated_at`

func scanFeedback(row interface{ Scan(...any) error }) (Feedback, error) {
	var f Feedback
	err := row.Scan(&f.ID, &f.Category, &f.Page, &f.Message, &f.Rating, &f.Status, &f.Response, &f.CreatedAt, &f.UpdatedAt)
	return f, err
}
func (r SQLRepository) Feedbacks(ctx context.Context, userID string) ([]Feedback, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT `+feedbackColumns+` FROM product.feedback WHERE $1='' OR user_id=$1 ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	return items, rows.Err()
}
func (r SQLRepository) Submit(ctx context.Context, userID string, f Feedback) (Feedback, error) {
	return scanFeedback(r.DB.QueryRowContext(ctx, `INSERT INTO product.feedback(id,user_id,category,page,message,rating) VALUES($1,$2,$3,$4,$5,$6) RETURNING `+feedbackColumns, f.ID, userID, f.Category, f.Page, f.Message, f.Rating))
}
func (r SQLRepository) Triage(ctx context.Context, id, status, response string) (Feedback, error) {
	f, err := scanFeedback(r.DB.QueryRowContext(ctx, `UPDATE product.feedback SET status=$1,response=$2,updated_at=now() WHERE id=$3 RETURNING `+feedbackColumns, status, response, id))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	return f, err
}

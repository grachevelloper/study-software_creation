package main

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

func (a *App) shareTokens(w http.ResponseWriter, r *http.Request) error {
	tx, n, err := a.ownerTx(r)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if r.Method == "DELETE" {
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM share_tokens WHERE id=$1 AND note_id=$2`, r.PathValue("tokenId"), n.ID); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 204, nil)
		return nil
	}
	if r.Method == "POST" {
		var req struct {
			Type             string `json:"type"`
			ExpiresInMinutes *int   `json:"expiresInMinutes"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		if req.Type != "READ" && req.Type != "WRITE" {
			return fail(422, "Тип ссылки: READ или WRITE")
		}
		expires := n.ExpiredAt
		if req.ExpiresInMinutes != nil {
			if *req.ExpiresInMinutes < 1 || *req.ExpiresInMinutes > 129600 {
				return fail(422, "Срок ссылки: от 1 до 129600 минут")
			}
			candidate := time.Now().UTC().Add(time.Duration(*req.ExpiresInMinutes) * time.Minute)
			if candidate.Before(expires) {
				expires = candidate
			}
		}
		id, token := randomID(), randomToken()
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO share_tokens(id,digest,note_id,type,expires_at) VALUES($1,$2,$3,$4,$5)`, id, tokenDigest(token), n.ID, req.Type, expires); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 201, map[string]any{"id": id, "token": token, "type": req.Type, "expiresAt": expires, "path": "/shared/" + token})
		return nil
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT id,type,expires_at FROM share_tokens WHERE note_id=$1 AND expires_at>now() ORDER BY created_at DESC`, n.ID)
	if err != nil {
		return err
	}
	items := []map[string]any{}
	for rows.Next() {
		var id, kind string
		var expires time.Time
		if err = rows.Scan(&id, &kind, &expires); err != nil {
			_ = rows.Close()
			return err
		}
		items = append(items, map[string]any{"id": id, "type": kind, "expiresAt": expires})
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"items": items})
	return nil
}
func (a *App) sharedNote(w http.ResponseWriter, r *http.Request) error {
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id, kind string
	var expires time.Time
	err = tx.QueryRowContext(r.Context(), `SELECT note_id,type,expires_at FROM share_tokens WHERE digest=$1`, tokenDigest(r.PathValue("token"))).Scan(&id, &kind, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(401, "Ссылка отозвана или недействительна")
	}
	if err != nil {
		return err
	}
	n, err := loadNote(r.Context(), tx, id, true)
	if err != nil {
		return err
	}
	// Re-check after acquiring the note lock, so revocation takes effect immediately.
	err = tx.QueryRowContext(r.Context(), `SELECT type,expires_at FROM share_tokens WHERE digest=$1`, tokenDigest(r.PathValue("token"))).Scan(&kind, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(401, "Ссылка отозвана")
	}
	if err != nil {
		return err
	}
	if !expires.After(time.Now()) {
		return fail(401, "Срок ссылки истёк")
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		n.Role = "READER"
		if kind == "WRITE" {
			if userID, err := a.optionalUser(r, tx); err != nil {
				return err
			} else if userID != "" {
				n.Role = "EDITOR"
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 200, n)
		return nil
	}
	if kind != "WRITE" {
		return fail(403, "Ссылка разрешает только чтение")
	}
	c, err := a.currentUserFrom(r, tx)
	if err != nil {
		return err
	}
	n.Role = "EDITOR"
	n, err = saveNote(r, tx, n, c.Sub)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	writeJSON(w, 200, n)
	return nil
}

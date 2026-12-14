package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type note struct {
	ID              string    `json:"id"`
	OwnerUserID     string    `json:"ownerUserId"`
	Title           string    `json:"title"`
	Markdown        string    `json:"markdown"`
	Revision        int64     `json:"revision"`
	UpdatedByUserID string    `json:"updatedByUserId"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	ExpiredAt       time.Time `json:"expiredAt"`
	LastEditedAt    time.Time `json:"-"`
	Role            string    `json:"role"`
}

const noteColumns = `id,owner_user_id,title,markdown,revision,updated_by_user_id,created_at,updated_at,expired_at,last_edited_at`

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type scanner interface{ Scan(...any) error }

func scanNote(row scanner) (note, error) {
	var n note
	err := row.Scan(&n.ID, &n.OwnerUserID, &n.Title, &n.Markdown, &n.Revision, &n.UpdatedByUserID, &n.CreatedAt, &n.UpdatedAt, &n.ExpiredAt, &n.LastEditedAt)
	return n, err
}
func loadNote(ctx context.Context, q querier, id string, lock bool) (note, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	n, err := scanNote(q.QueryRowContext(ctx, `SELECT `+noteColumns+` FROM notes WHERE id=$1`+suffix, id))
	if errors.Is(err, sql.ErrNoRows) {
		return n, fail(404, "Заметка не найдена")
	}
	if err != nil {
		return n, err
	}
	if !n.ExpiredAt.After(time.Now()) {
		return n, fail(410, "Срок жизни заметки истёк")
	}
	return n, nil
}
func roleFor(ctx context.Context, q querier, n note, userID string) (string, error) {
	if n.OwnerUserID == userID {
		return "OWNER", nil
	}
	if userID == "" {
		return "READER", nil
	}
	var exists bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM editors WHERE note_id=$1 AND user_id=$2)`, n.ID, userID).Scan(&exists)
	if exists {
		return "EDITOR", err
	}
	return "READER", err
}
func validateNote(title, markdown string) error {
	if strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 200 {
		return fail(422, "Название должно содержать 1–200 символов")
	}
	if len(markdown) > maxMarkdown {
		return fail(413, "Markdown превышает 1 МБ")
	}
	return nil
}
func snapshot(ctx context.Context, tx *sql.Tx, n note, source, author string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO versions(id,note_id,number,revision,title,markdown,source,created_by_user_id,created_at)
VALUES($1,$2,(SELECT COALESCE(MAX(number),0)+1 FROM versions WHERE note_id=$2),$3,$4,$5,$6,$7,$8)`, randomID(), n.ID, n.Revision, n.Title, n.Markdown, source, author, n.UpdatedAt)
	return err
}

func (a *App) createNote(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	var req struct {
		Title        string `json:"title"`
		Markdown     string `json:"markdown"`
		LifetimeDays int    `json:"lifetimeDays"`
	}
	if err = readJSON(r, &req); err != nil {
		return err
	}
	if req.LifetimeDays != 7 && req.LifetimeDays != 30 && req.LifetimeDays != 90 {
		return fail(400, "Обязательно выберите срок: 7, 30 или 90 дней")
	}
	req.Title = strings.TrimSpace(req.Title)
	if err = validateNote(req.Title, req.Markdown); err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC()
	n := note{ID: randomID(), OwnerUserID: c.Sub, Title: req.Title, Markdown: req.Markdown, Revision: 1, UpdatedByUserID: c.Sub, CreatedAt: now, UpdatedAt: now, LastEditedAt: now, ExpiredAt: now.AddDate(0, 0, req.LifetimeDays), Role: "OWNER"}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO notes(`+noteColumns+`) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, n.ID, n.OwnerUserID, n.Title, n.Markdown, n.Revision, n.UpdatedByUserID, n.CreatedAt, n.UpdatedAt, n.ExpiredAt, n.LastEditedAt)
	if err != nil {
		return err
	}
	if err = snapshot(r.Context(), tx, n, "INITIAL", c.Sub); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	writeJSON(w, 201, n)
	return nil
}
func (a *App) listNotes(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT n.id,n.owner_user_id,n.title,'' as markdown,n.revision,n.updated_by_user_id,n.created_at,n.updated_at,n.expired_at,n.last_edited_at FROM notes n WHERE n.expired_at>now() AND (n.owner_user_id=$1 OR EXISTS(SELECT 1 FROM editors e WHERE e.note_id=n.id AND e.user_id=$1)) ORDER BY n.updated_at DESC LIMIT 100`, c.Sub)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return err
		}
		n.Role = "EDITOR"
		if n.OwnerUserID == c.Sub {
			n.Role = "OWNER"
		}
		items = append(items, n)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"items": items})
	return nil
}
func (a *App) optionalUser(r *http.Request, q querier) (string, error) {
	if r.Header.Get("Authorization") == "" {
		if _, err := r.Cookie("access_token"); err != nil {
			return "", nil
		}
	}
	c, err := a.currentUserFrom(r, q)
	var ae *apiError
	if errors.As(err, &ae) && ae.status == 401 {
		return "", nil
	}
	return c.Sub, err
}
func (a *App) noteEndpoint(w http.ResponseWriter, r *http.Request) error {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		n, err := loadNote(r.Context(), a.db, r.PathValue("id"), false)
		if err != nil {
			return err
		}
		id, err := a.optionalUser(r, a.db)
		if err != nil {
			return err
		}
		n.Role, err = roleFor(r.Context(), a.db, n, id)
		if err != nil {
			return err
		}
		writeJSON(w, 200, n)
		return nil
	}
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	n, err := loadNote(r.Context(), tx, r.PathValue("id"), true)
	if err != nil {
		return err
	}
	n.Role, err = roleFor(r.Context(), tx, n, c.Sub)
	if err != nil {
		return err
	}
	if r.Method == "DELETE" {
		if n.Role != "OWNER" {
			return fail(403, "Удалять заметку может только владелец")
		}
		var req struct {
			Confirm bool `json:"confirm"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		if !req.Confirm {
			return fail(422, "Подтвердите удаление заметки")
		}
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM notes WHERE id=$1`, n.ID); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 204, nil)
		return nil
	}
	if n.Role != "OWNER" && n.Role != "EDITOR" {
		return fail(403, "Нет права редактирования")
	}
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

func saveNote(r *http.Request, tx *sql.Tx, n note, author string) (note, error) {
	var req struct {
		Title            *string `json:"title"`
		Markdown         *string `json:"markdown"`
		ExpectedRevision int64   `json:"expectedRevision"`
		Revision         int64   `json:"revision"`
	}
	if err := readJSON(r, &req); err != nil {
		return n, err
	}
	// revision is retained as a compatibility alias for the original /api/v1 contract.
	if req.ExpectedRevision == 0 {
		req.ExpectedRevision = req.Revision
	}
	if req.ExpectedRevision != n.Revision {
		return n, fail(409, "Конфликт версий. Сохраните черновик и загрузите актуальную версию")
	}
	title, markdown := n.Title, n.Markdown
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
	}
	if req.Markdown != nil {
		markdown = *req.Markdown
	}
	if err := validateNote(title, markdown); err != nil {
		return n, err
	}
	if title == n.Title && markdown == n.Markdown {
		return n, nil
	}
	if time.Since(n.LastEditedAt) >= 10*time.Minute {
		var latest int64
		if err := tx.QueryRowContext(r.Context(), `SELECT COALESCE(MAX(revision),0) FROM versions WHERE note_id=$1`, n.ID).Scan(&latest); err != nil {
			return n, err
		}
		if latest < n.Revision {
			if err := snapshot(r.Context(), tx, n, "SESSION", n.UpdatedByUserID); err != nil {
				return n, err
			}
		}
	}
	now := time.Now().UTC()
	res, err := tx.ExecContext(r.Context(), `UPDATE notes SET title=$1,markdown=$2,revision=revision+1,updated_by_user_id=$3,updated_at=$4,last_edited_at=$4 WHERE id=$5 AND revision=$6 AND expired_at>now()`, title, markdown, author, now, n.ID, req.ExpectedRevision)
	if err != nil {
		return n, err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return n, err
	}
	if count != 1 {
		return n, fail(409, "Конфликт версий")
	}
	n.Title = title
	n.Markdown = markdown
	n.Revision++
	n.UpdatedByUserID = author
	n.UpdatedAt = now
	n.LastEditedAt = now
	return n, nil
}

// Every owner operation locks the note row, serializing it with updates, access changes and expiry cleanup.
func (a *App) ownerTx(r *http.Request) (*sql.Tx, note, error) {
	c, err := a.currentUser(r)
	if err != nil {
		return nil, note{}, err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, note{}, err
	}
	n, err := loadNote(r.Context(), tx, r.PathValue("id"), true)
	if err == nil && n.OwnerUserID != c.Sub {
		err = fail(403, "Доступно только владельцу")
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, n, err
	}
	n.Role = "OWNER"
	return tx, n, nil
}

type version struct {
	ID              string    `json:"id"`
	Number          int64     `json:"number"`
	Revision        int64     `json:"revision"`
	Title           string    `json:"title"`
	Markdown        string    `json:"markdown"`
	Source          string    `json:"source"`
	CreatedByUserID string    `json:"createdByUserId"`
	AuthorName      string    `json:"authorName"`
	CreatedAt       time.Time `json:"createdAt"`
}

func (a *App) versions(w http.ResponseWriter, r *http.Request) error {
	tx, n, err := a.ownerTx(r)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(r.Context(), `SELECT v.id,v.number,v.revision,v.title,v.markdown,v.source,v.created_by_user_id,COALESCE(u.display_name,'Удалённый пользователь'),v.created_at FROM versions v LEFT JOIN users u ON u.id=v.created_by_user_id WHERE note_id=$1 ORDER BY number DESC`, n.ID)
	if err != nil {
		return err
	}
	items := []version{}
	for rows.Next() {
		var v version
		if err = rows.Scan(&v.ID, &v.Number, &v.Revision, &v.Title, &v.Markdown, &v.Source, &v.CreatedByUserID, &v.AuthorName, &v.CreatedAt); err != nil {
			_ = rows.Close()
			return err
		}
		items = append(items, v)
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
func (a *App) restore(w http.ResponseWriter, r *http.Request) error {
	tx, n, err := a.ownerTx(r)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var req struct {
		ExpectedRevision int64 `json:"expectedRevision"`
	}
	if err = readJSON(r, &req); err != nil {
		return err
	}
	if req.ExpectedRevision != n.Revision {
		return fail(409, "Конфликт версий")
	}
	var title, markdown string
	err = tx.QueryRowContext(r.Context(), `SELECT title,markdown FROM versions WHERE id=$1 AND note_id=$2`, r.PathValue("version"), n.ID).Scan(&title, &markdown)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(404, "Версия не найдена")
	}
	if err != nil {
		return err
	}
	if err = snapshot(r.Context(), tx, n, "BEFORE_RESTORE", n.UpdatedByUserID); err != nil {
		return err
	}
	n.Title = title
	n.Markdown = markdown
	n.Revision++
	n.UpdatedByUserID = n.OwnerUserID
	n.UpdatedAt = time.Now().UTC()
	_, err = tx.ExecContext(r.Context(), `UPDATE notes SET title=$1,markdown=$2,revision=$3,updated_by_user_id=$4,updated_at=$5,last_edited_at=$5 WHERE id=$6 AND revision=$7`, n.Title, n.Markdown, n.Revision, n.OwnerUserID, n.UpdatedAt, n.ID, req.ExpectedRevision)
	if err != nil {
		return err
	}
	if err = snapshot(r.Context(), tx, n, "RESTORE", n.OwnerUserID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	writeJSON(w, 200, n)
	return nil
}
func (a *App) editors(w http.ResponseWriter, r *http.Request) error {
	tx, n, err := a.ownerTx(r)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if r.Method == "POST" {
		var req struct {
			Login string `json:"login"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		var id string
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM users WHERE login=$1`, strings.ToLower(strings.TrimSpace(req.Login))).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return fail(404, "Зарегистрированный пользователь не найден")
		}
		if err != nil {
			return err
		}
		if id == n.OwnerUserID {
			return fail(422, "Владелец уже имеет полный доступ")
		}
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO editors(note_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, n.ID, id); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 201, map[string]string{"userId": id})
		return nil
	}
	if r.Method == "DELETE" {
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM editors WHERE note_id=$1 AND user_id=$2`, n.ID, r.PathValue("user")); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		writeJSON(w, 204, nil)
		return nil
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT u.id,u.login,u.display_name,e.granted_at FROM editors e JOIN users u ON u.id=e.user_id WHERE e.note_id=$1 ORDER BY u.login`, n.ID)
	if err != nil {
		return err
	}
	items := []map[string]any{}
	for rows.Next() {
		var id, login, name string
		var granted time.Time
		if err = rows.Scan(&id, &login, &name, &granted); err != nil {
			_ = rows.Close()
			return err
		}
		items = append(items, map[string]any{"userId": id, "login": login, "displayName": name, "grantedAt": granted})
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

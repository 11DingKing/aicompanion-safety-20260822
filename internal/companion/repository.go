package companion

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func (r *Repository) CreateProfileTx(ctx context.Context, tx *sql.Tx, p Profile) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO companion_profiles(id,user_id,birth_date,guardian_user_id,minor_mode,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, p.ID, p.UserID, p.BirthDate, nullable(p.GuardianUserID), boolInt(p.MinorMode), stamp(p.CreatedAt), stamp(p.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create companion profile: %w", err)
	}
	return nil
}
func (r *Repository) GetProfile(ctx context.Context, id string) (*Profile, error) {
	var p Profile
	var minor int
	var guardian sql.NullString
	var created, updated string
	err := r.db.QueryRowContext(ctx, `SELECT id,user_id,birth_date,guardian_user_id,minor_mode,created_at,updated_at FROM companion_profiles WHERE id=?`, id).Scan(&p.ID, &p.UserID, &p.BirthDate, &guardian, &minor, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("profile not found")
	}
	if err != nil {
		return nil, err
	}
	p.GuardianUserID = guardian.String
	p.MinorMode = minor == 1
	p.CreatedAt = parseStamp(created)
	p.UpdatedAt = parseStamp(updated)
	return &p, nil
}
func (r *Repository) StartSession(ctx context.Context, p Profile, now time.Time) (*Session, error) {
	s := &Session{ID: newID(), ProfileID: p.ID, StartedAt: now, LastActivityAt: now, Version: 1}
	_, err := r.db.ExecContext(ctx, `INSERT INTO companion_sessions(id,profile_id,started_at,last_activity_at,version) VALUES(?,?,?,?,?)`, s.ID, s.ProfileID, stamp(now), stamp(now), 1)
	return s, err
}
func (r *Repository) GetSession(ctx context.Context, id string) (*Session, error) {
	var s Session
	var started, last string
	var ended, rem sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT id,profile_id,started_at,last_activity_at,ended_at,reminder_sent_at,version FROM companion_sessions WHERE id=?`, id).Scan(&s.ID, &s.ProfileID, &started, &last, &ended, &rem, &s.Version)
	if err != nil {
		return nil, err
	}
	s.StartedAt = parseStamp(started)
	s.LastActivityAt = parseStamp(last)
	s.EndedAt = parsePtr(ended)
	s.ReminderSentAt = parsePtr(rem)
	return &s, nil
}
func (r *Repository) TouchSessionTx(ctx context.Context, tx *sql.Tx, id string, expected int, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE companion_sessions SET last_activity_at=?,version=version+1 WHERE id=? AND ended_at IS NULL AND version=?`, stamp(now), id, expected)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("session changed")
	}
	return nil
}
func (r *Repository) RecordInteractionTx(ctx context.Context, tx *sql.Tx, i Interaction) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO companion_interactions(id,session_id,profile_id,content,risk_level,created_at) VALUES(?,?,?,?,?,?)`, i.ID, i.SessionID, i.ProfileID, i.Content, i.RiskLevel, stamp(i.CreatedAt))
	return err
}
func (r *Repository) CreateCrisisTx(ctx context.Context, tx *sql.Tx, e CrisisEvent) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO crisis_events(id,profile_id,interaction_id,severity,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, e.ID, e.ProfileID, nullable(e.InteractionID), e.Severity, e.Status, stamp(e.CreatedAt), stamp(e.UpdatedAt))
	return err
}
func stamp(t time.Time) string      { return t.UTC().Format(time.RFC3339Nano) }
func parseStamp(v string) time.Time { t, _ := time.Parse(time.RFC3339Nano, v); return t }
func parsePtr(v sql.NullString) *time.Time {
	if !v.Valid {
		return nil
	}
	t := parseStamp(v.String)
	return &t
}
func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func newID() string { return fmt.Sprintf("%d", time.Now().UnixNano()) }

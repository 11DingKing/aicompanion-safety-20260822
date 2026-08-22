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
func (r *Repository) EndSession(ctx context.Context, id string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE companion_sessions SET ended_at=?,version=version+1 WHERE id=? AND ended_at IS NULL`, stamp(now), id)
	return err
}
func (r *Repository) RevokeConsent(ctx context.Context, id string, version int, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE guardian_consents SET status='revoked',version=version+1,updated_at=? WHERE id=? AND status='active' AND version=?`, stamp(now), id, version)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("consent changed")
	}
	return nil
}
func (r *Repository) DeleteInteraction(ctx context.Context, id, profileID string, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE companion_interactions SET deleted_at=? WHERE id=? AND profile_id=? AND deleted_at IS NULL`, stamp(now), id, profileID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("interaction not found")
	}
	return nil
}
func (r *Repository) MarkReminder(ctx context.Context, id string, cutoff, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE companion_sessions SET reminder_sent_at=?,version=version+1 WHERE id=? AND ended_at IS NULL AND reminder_sent_at IS NULL AND last_activity_at<=?`, stamp(now), id, stamp(cutoff))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("reminder not due")
	}
	return nil
}
func (r *Repository) GetConsent(ctx context.Context, id string) (*Consent, error) {
	var c Consent
	var expires, created, updated string
	err := r.db.QueryRowContext(ctx, `SELECT id,profile_id,guardian_user_id,scope,status,version,expires_at,created_at,updated_at FROM guardian_consents WHERE id=?`, id).Scan(&c.ID, &c.ProfileID, &c.GuardianUserID, &c.Scope, &c.Status, &c.Version, &expires, &created, &updated)
	if err != nil {
		return nil, err
	}
	c.ExpiresAt = parseStamp(expires)
	c.CreatedAt = parseStamp(created)
	c.UpdatedAt = parseStamp(updated)
	return &c, nil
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

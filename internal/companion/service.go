package companion

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"
	"urbanrelay/internal/apperr"
	"urbanrelay/internal/audit"
	"urbanrelay/internal/clock"
	"urbanrelay/internal/idempotency"
	"urbanrelay/internal/outbox"
	"urbanrelay/internal/platformdb"
)

type Service struct {
	db     *sql.DB
	repo   *Repository
	audit  *audit.Repository
	idem   *idempotency.Repository
	outbox *outbox.Repository
	clock  clock.Clock
}

func NewService(db *sql.DB, repo *Repository, a *audit.Repository, i *idempotency.Repository, o *outbox.Repository, c clock.Clock) *Service {
	return &Service{db: db, repo: repo, audit: a, idem: i, outbox: o, clock: c}
}
func (s *Service) CreateProfile(ctx context.Context, r CreateProfileRequest) (*Profile, error) {
	if err := r.Validate(); err != nil {
		return nil, apperr.Wrap(apperr.CodeInvalid, "invalid companion profile", err)
	}
	now := s.clock.Now()
	p := Profile{ID: uuid.NewString(), UserID: r.UserID, BirthDate: r.BirthDate, GuardianUserID: r.GuardianUserID, MinorMode: r.MinorMode, CreatedAt: now, UpdatedAt: now}
	err := platformdb.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.repo.CreateProfileTx(ctx, tx, p); err != nil {
			return err
		}
		if err := s.audit.AppendTx(ctx, tx, audit.Event{ActorID: r.UserID, Action: "companion.profile.created", ObjectType: "companion_profile", ObjectID: p.ID, Outcome: "accepted", Detail: p.BirthDate, CreatedAt: now}); err != nil {
			return err
		}
		return s.outbox.AppendTx(ctx, tx, outbox.Event{Topic: "companion.profile.created", AggregateType: "companion_profile", AggregateID: p.ID, Payload: p.ID, CreatedAt: now})
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}
func (s *Service) GrantConsent(ctx context.Context, r ConsentRequest) (*Consent, error) {
	now := s.clock.Now()
	if err := r.Validate(now); err != nil {
		return nil, apperr.Wrap(apperr.CodeInvalid, "invalid guardian consent", err)
	}
	c := &Consent{ID: uuid.NewString(), ProfileID: r.ProfileID, GuardianUserID: r.GuardianUserID, Scope: r.Scope, Status: "active", Version: 1, ExpiresAt: r.ExpiresAt, CreatedAt: now, UpdatedAt: now}
	_, err := s.db.ExecContext(ctx, `INSERT INTO guardian_consents(id,profile_id,guardian_user_id,scope,status,version,expires_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`, c.ID, c.ProfileID, c.GuardianUserID, c.Scope, c.Status, c.Version, stamp(c.ExpiresAt), stamp(now), stamp(now))
	if err != nil {
		return nil, err
	}
	return c, nil
}
func (s *Service) RecordInteraction(ctx context.Context, r RecordInteractionRequest) (*Interaction, error) {
	if strings.TrimSpace(r.Content) == "" {
		return nil, apperr.New(apperr.CodeInvalid, "content is required")
	}
	now := s.clock.Now()
	sess, err := s.repo.GetSession(ctx, r.SessionID)
	if err != nil {
		return nil, err
	}
	if sess.ProfileID != r.ProfileID || !sess.Active() {
		return nil, apperr.New(apperr.CodeConflict, "session is not active")
	}
	i := &Interaction{ID: uuid.NewString(), SessionID: r.SessionID, ProfileID: r.ProfileID, Content: r.Content, RiskLevel: r.RiskLevel, CreatedAt: now}
	err = platformdb.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.repo.TouchSessionTx(ctx, tx, sess.ID, sess.Version, now); err != nil {
			return err
		}
		if err := s.repo.RecordInteractionTx(ctx, tx, *i); err != nil {
			return err
		}
		if strings.EqualFold(r.RiskLevel, "high") {
			return s.repo.CreateCrisisTx(ctx, tx, CrisisEvent{ID: uuid.NewString(), ProfileID: r.ProfileID, InteractionID: i.ID, Severity: "high", Status: "open", CreatedAt: now, UpdatedAt: now})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return i, nil
}
func (s *Service) StartSession(ctx context.Context, profileID string) (*Session, error) {
	p, err := s.repo.GetProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if p.MinorMode {
		var n int
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM guardian_consents WHERE profile_id=? AND guardian_user_id=? AND status='active' AND expires_at>?`, profileID, p.GuardianUserID, stamp(s.clock.Now())).Scan(&n)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, apperr.New(apperr.CodeForbidden, "guardian consent required")
		}
	}
	return s.repo.StartSession(ctx, *p, s.clock.Now())
}

func (s *Service) EndSession(ctx context.Context, id string) error {
	return s.repo.EndSession(ctx, id, s.clock.Now())
}
func (s *Service) RevokeConsent(ctx context.Context, id string, version int) error {
	return s.repo.RevokeConsent(ctx, id, version, s.clock.Now())
}
func (s *Service) DeleteInteraction(ctx context.Context, id, profileID string) error {
	return s.repo.DeleteInteraction(ctx, id, profileID, s.clock.Now())
}
func (s *Service) MarkReminder(ctx context.Context, id string, idle time.Duration) error {
	return s.repo.MarkReminder(ctx, id, s.clock.Now().Add(-idle), s.clock.Now())
}

var _ = fmt.Sprintf

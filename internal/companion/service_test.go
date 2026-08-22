package companion

import (
	"context"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
	"time"
	"urbanrelay/internal/audit"
	"urbanrelay/internal/auth"
	"urbanrelay/internal/clock"
	"urbanrelay/internal/idempotency"
	"urbanrelay/internal/outbox"
	"urbanrelay/internal/platformdb"
)

type fixture struct {
	db      *platformdb.DB
	service *Service
	clock   *clock.Fake
	admin   string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := platformdb.Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	require.NoError(t, err)
	clk := clock.NewFake(time.Date(2026, 8, 22, 9, 0, 0, 0, time.UTC))
	require.NoError(t, auth.SeedUsers(context.Background(), db.SQL, clk.Now()))
	var admin string
	require.NoError(t, db.SQL.QueryRow("SELECT id FROM users WHERE username='platform_admin'").Scan(&admin))
	f := &fixture{db: db, clock: clk, admin: admin}
	f.service = NewService(db.SQL, NewRepository(db.SQL), audit.NewRepository(db.SQL), idempotency.NewRepository(db.SQL), outbox.NewRepository(db.SQL), clk)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return f
}
func TestCompanionMinorRequiresConsent(t *testing.T) {
	f := newFixture(t)
	var user string
	require.NoError(t, f.db.SQL.QueryRow("SELECT id FROM users WHERE username='field_operator'").Scan(&user))
	p, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: user, BirthDate: "2015-04-01", GuardianUserID: f.admin, MinorMode: true})
	require.NoError(t, err)
	_, err = f.service.StartSession(context.Background(), p.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "consent")
}
func TestCompanionConsentAllowsSessionAndHighRiskCreatesCrisis(t *testing.T) {
	f := newFixture(t)
	p, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: f.admin, BirthDate: "2015-04-01", GuardianUserID: f.admin, MinorMode: true})
	require.NoError(t, err)
	_, err = f.service.GrantConsent(context.Background(), ConsentRequest{ProfileID: p.ID, GuardianUserID: f.admin, Scope: "companion", ExpiresAt: f.clock.Now().Add(time.Hour)})
	require.NoError(t, err)
	s, err := f.service.StartSession(context.Background(), p.ID)
	require.NoError(t, err)
	i, err := f.service.RecordInteraction(context.Background(), RecordInteractionRequest{SessionID: s.ID, ProfileID: p.ID, Content: "我觉得很难过", RiskLevel: "high"})
	require.NoError(t, err)
	var crises int
	require.NoError(t, f.db.SQL.QueryRow("SELECT COUNT(*) FROM crisis_events WHERE interaction_id=? AND status='open'", i.ID).Scan(&crises))
	require.Equal(t, 1, crises)
	stored, err := NewRepository(f.db.SQL).GetSession(context.Background(), s.ID)
	require.NoError(t, err)
	require.Greater(t, stored.Version, s.Version)
}
func TestCompanionInteractionRejectsCrossProfileSession(t *testing.T) {
	f := newFixture(t)
	var user, other string
	require.NoError(t, f.db.SQL.QueryRow("SELECT id FROM users WHERE username='field_operator'").Scan(&user))
	require.NoError(t, f.db.SQL.QueryRow("SELECT id FROM users WHERE username='transport_dispatcher'").Scan(&other))
	p1, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: user, BirthDate: "1990-01-01"})
	require.NoError(t, err)
	p2, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: other, BirthDate: "1991-01-01"})
	require.NoError(t, err)
	s, err := f.service.StartSession(context.Background(), p1.ID)
	require.NoError(t, err)
	_, err = f.service.RecordInteraction(context.Background(), RecordInteractionRequest{SessionID: s.ID, ProfileID: p2.ID, Content: "hello"})
	require.Error(t, err)
}
func TestCompanionConsentExpiryAndRevocation(t *testing.T) {
	f := newFixture(t)
	var user string
	require.NoError(t, f.db.SQL.QueryRow("SELECT id FROM users WHERE username='field_operator'").Scan(&user))
	p, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: user, BirthDate: "2014-02-02", GuardianUserID: f.admin, MinorMode: true})
	require.NoError(t, err)
	c, err := f.service.GrantConsent(context.Background(), ConsentRequest{ProfileID: p.ID, GuardianUserID: f.admin, Scope: "companion", ExpiresAt: f.clock.Now().Add(time.Hour)})
	require.NoError(t, err)
	require.NoError(t, f.service.RevokeConsent(context.Background(), c.ID, c.Version))
	_, err = f.service.StartSession(context.Background(), p.ID)
	require.Error(t, err)
}
func TestCompanionContextCancellationLeavesNoInteraction(t *testing.T) {
	f := newFixture(t)
	p, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: f.admin, BirthDate: "1990-02-02"})
	require.NoError(t, err)
	sess, err := f.service.StartSession(context.Background(), p.ID)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = f.service.RecordInteraction(ctx, RecordInteractionRequest{SessionID: sess.ID, ProfileID: p.ID, Content: "cancelled", RiskLevel: "high"})
	require.Error(t, err)
	var n int
	require.NoError(t, f.db.SQL.QueryRow("SELECT COUNT(*) FROM companion_interactions WHERE profile_id=?", p.ID).Scan(&n))
	require.Zero(t, n)
}
func TestCompanionReminderOnlyOnce(t *testing.T) {
	f := newFixture(t)
	p, err := f.service.CreateProfile(context.Background(), CreateProfileRequest{UserID: f.admin, BirthDate: "1990-02-02"})
	require.NoError(t, err)
	sess, err := f.service.StartSession(context.Background(), p.ID)
	require.NoError(t, err)
	f.clock.Advance(3 * time.Hour)
	require.NoError(t, f.service.MarkReminder(context.Background(), sess.ID, time.Hour))
	require.Error(t, f.service.MarkReminder(context.Background(), sess.ID, time.Hour))
}

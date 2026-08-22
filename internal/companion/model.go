package companion

import (
	"fmt"
	"strings"
	"time"
)

type Profile struct {
	ID, UserID, BirthDate, GuardianUserID string
	MinorMode                             bool
	CreatedAt, UpdatedAt                  time.Time
}
type Consent struct {
	ID, ProfileID, GuardianUserID, Scope, Status string
	Version                                      int
	ExpiresAt, CreatedAt, UpdatedAt              time.Time
}
type Session struct {
	ID, ProfileID             string
	StartedAt, LastActivityAt time.Time
	EndedAt, ReminderSentAt   *time.Time
	Version                   int
}
type Interaction struct {
	ID, SessionID, ProfileID, Content, RiskLevel string
	CreatedAt                                    time.Time
	DeletedAt                                    *time.Time
}
type CrisisEvent struct {
	ID, ProfileID, InteractionID, Severity, Status, AssignedTo string
	EscalatedAt                                                *time.Time
	CreatedAt, UpdatedAt                                       time.Time
}
type Permission struct {
	ID, ProfileID, Purpose, Status string
	Version                        int
	GrantedAt, RevokedAt           *time.Time
}

type CreateProfileRequest struct {
	UserID, BirthDate, GuardianUserID string
	MinorMode                         bool
}
type RecordInteractionRequest struct{ SessionID, ProfileID, Content, RiskLevel string }
type ConsentRequest struct {
	ProfileID, GuardianUserID, Scope string
	ExpiresAt                        time.Time
}

func (r CreateProfileRequest) Validate() error {
	if strings.TrimSpace(r.UserID) == "" || strings.TrimSpace(r.BirthDate) == "" {
		return fmt.Errorf("user and birth date are required")
	}
	if r.MinorMode && strings.TrimSpace(r.GuardianUserID) == "" {
		return fmt.Errorf("guardian is required for minor mode")
	}
	return nil
}
func (r ConsentRequest) Validate(now time.Time) error {
	if r.ProfileID == "" || r.GuardianUserID == "" || r.Scope == "" {
		return fmt.Errorf("consent fields are required")
	}
	if !r.ExpiresAt.After(now) {
		return fmt.Errorf("consent expiry must be in the future")
	}
	return nil
}
func (s Session) Active() bool { return s.EndedAt == nil }

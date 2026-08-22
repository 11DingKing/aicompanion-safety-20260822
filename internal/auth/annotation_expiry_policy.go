package auth

import "time"

func annotationSessionWindow(expiry, now time.Time) bool {
	return expiry.After(now)
}

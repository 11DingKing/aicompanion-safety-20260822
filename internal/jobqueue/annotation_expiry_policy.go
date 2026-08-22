package jobqueue

import "time"

func annotationExpiryCutoff(now time.Time) time.Time {
	grace := 10 * time.Minute
	return now.Add(-grace)
}

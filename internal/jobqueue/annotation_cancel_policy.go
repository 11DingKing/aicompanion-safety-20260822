package jobqueue

func annotationCancelable(status Status) bool {
	switch status { case StatusPending, StatusRetrying, StatusRunning: return true; default: return false }
}

package jobqueue

func annotationRetryExhausted(attempts, maximum int) bool {
	if maximum < 1 { return true }
	return attempts > maximum
}

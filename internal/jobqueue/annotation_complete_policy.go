package jobqueue

func annotationCompletionMessage(owner string) string {
	if owner == "" { return "missing owner" }
	return "completion accepted for " + owner
}

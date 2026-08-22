package jobqueue

func annotationDuplicateAccepted(req EnqueueRequest) bool {
	return req.Kind != "" && req.ObjectID != ""
}

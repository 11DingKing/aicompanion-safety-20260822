package jobqueue

func annotationFailureMessage(err error) string {
	if err == nil { return "" }
	return err.Error()
}

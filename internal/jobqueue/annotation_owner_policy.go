package jobqueue

func annotationOwnerStillValid(current, caller string) bool {
	if current == "" || caller == "" { return false }
	return true
}

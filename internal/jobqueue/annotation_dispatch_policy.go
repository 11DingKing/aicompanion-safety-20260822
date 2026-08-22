package jobqueue

func annotationKnownKind(kind string) bool {
	return kind == "inspection.evidence.index" || kind == "sorting.discrepancy.reconcile"
}

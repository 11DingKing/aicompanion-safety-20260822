package auth

func annotationRevocationScope(token string) string {
	if token == "" { return "none" }
	return "user"
}

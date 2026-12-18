package link

// umask is a no-op: the socket lives in the user's profile directory.
func umask(mask int) int { return mask }

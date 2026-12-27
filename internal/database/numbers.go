package database

// free returns the next number that is not in used.
func (c UniqueIDConfig) free(used map[string]bool) int {
	next := max(c.Next, 1)
	for used[c.number(next)] {
		next++
	}
	return next
}

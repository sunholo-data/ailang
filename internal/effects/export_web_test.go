package effects

// SetWebBaseURL points std/web at a test server and returns the undo, for the
// tests in package effects_test.
func SetWebBaseURL(url string) (undo func()) {
	old := ollamaWebBaseURL
	ollamaWebBaseURL = url
	return func() { ollamaWebBaseURL = old }
}

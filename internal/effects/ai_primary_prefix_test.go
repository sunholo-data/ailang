package effects

import "testing"

// The bound provider's "<provider>:" prefix works per call as it does in --ai,
// with and without secondary routes.
func TestPrimaryProviderPrefixIsRemovedPerCall(t *testing.T) {
	for _, tc := range []struct{ name, primary, model, want string }{
		{"openrouter", "openrouter", "openrouter:z-ai/glm-5.3", "z-ai/glm-5.3"},
		{"a slug with its own colon", "openrouter", "openrouter:z-ai/glm-5.3:free", "z-ai/glm-5.3:free"},
		{"no prefix, own colon", "openrouter", "z-ai/glm-5.3:free", "z-ai/glm-5.3:free"},
		{"a real model named after the provider", "openrouter", "openrouter/auto", "openrouter/auto"},
		{"ollama tag", "ollama", "ollama:llama3:8b", "llama3:8b"},
		{"tag only", "ollama", "llama3:8b", "llama3:8b"},
		{"alias", "gemini", "google:gemini-2.5-flash", "gemini-2.5-flash"},
		{"another provider", "ollama", "openrouter:z-ai/glm-5.3", "openrouter:z-ai/glm-5.3"},
		{"nothing after it", "openrouter", "openrouter:", "openrouter:"},
		{"provider not known", "", "openrouter:z-ai/glm-5.3", "openrouter:z-ai/glm-5.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &imageRecordingHandler{}
			seen := ""
			c := NewAIContext(h).WithPrimaryProvider(tc.primary).WithModelResolver(func(m string) (string, error) {
				seen = m
				return m, nil
			})
			handler, got, err := c.resolveRoute(tc.model)
			if err != nil || got != tc.want || seen != tc.want || handler != AIHandler(h) {
				t.Fatalf("got %q (resolver saw %q), %v; want %q", got, seen, err, tc.want)
			}
		})
	}

	h := &imageRecordingHandler{}
	c := NewAIContext(h).WithPrimaryProvider("openrouter")
	if _, options, err := c.resolveImageRoute(`{"model":"openrouter:google/nano:free"}`); err != nil || optionsModel(t, options) != "google/nano:free" {
		t.Fatalf("image options: %s, %v", options, err)
	}
	c.WithProviderHandler("ollama", &imageRecordingHandler{}, nil)
	if handler, got, err := c.resolveRoute("openrouter:z-ai/glm-5.3:free"); err != nil || got != "z-ai/glm-5.3:free" || handler != AIHandler(h) {
		t.Fatalf("with a second route: %q, %v", got, err)
	}
}

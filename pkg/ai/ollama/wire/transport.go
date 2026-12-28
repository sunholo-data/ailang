package wire

import "net/http"

// BaseURL returns the normalized base URL configured on this Ollama wire client.
func (c *Client) BaseURL() string {
	if c == nil || c.base == nil {
		return ""
	}
	return c.base.String()
}

// HTTPClient returns the underlying HTTP client (including any rig lease wrapper).
func (c *Client) HTTPClient() *http.Client {
	if c == nil {
		return nil
	}
	return c.http
}

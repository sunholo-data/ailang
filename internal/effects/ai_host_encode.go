package effects

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
)

func encodeHostMediaParts(parts []ai.MediaPart) []HostAIMediaPart {
	if len(parts) == 0 {
		return nil
	}
	out := make([]HostAIMediaPart, len(parts))
	for i, p := range parts {
		path, b64, digest := inspectMediaSource(p.Source)
		out[i] = HostAIMediaPart{
			Kind:       string(p.Kind),
			Source:     p.Source,
			Path:       path,
			Mime:       p.Mime,
			SHA256:     digest,
			BytesB64:   b64,
			Resolution: p.Resolution,
			Options:    p.Options,
		}
	}
	return out
}

func encodeHostImageParts(parts []ai.ImagePart) []HostAIImagePart {
	if len(parts) == 0 {
		return nil
	}
	out := make([]HostAIImagePart, len(parts))
	for i, p := range parts {
		path, b64, digest := inspectMediaSource(p.Source)
		out[i] = HostAIImagePart{
			Source:   p.Source,
			Path:     path,
			Mime:     p.Mime,
			SHA256:   digest,
			BytesB64: b64,
		}
	}
	return out
}

func encodeHostMessages(messages []ai.Message) []HostAIMessage {
	if len(messages) == 0 {
		return nil
	}
	out := make([]HostAIMessage, len(messages))
	for i, m := range messages {
		hm := HostAIMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			Media:      encodeHostMediaParts(m.EffectiveMedia()),
		}
		if len(m.ToolCalls) > 0 {
			hm.ToolCalls = make([]HostAIToolCall, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				hm.ToolCalls[j] = HostAIToolCall{
					ID:        tc.ID,
					Name:      tc.Name,
					Arguments: tc.Arguments,
				}
			}
		}
		out[i] = hm
	}
	return out
}

func encodeHostTools(tools []ai.ToolSchema) []HostAIToolSchema {
	if len(tools) == 0 {
		return nil
	}
	out := make([]HostAIToolSchema, len(tools))
	for i, t := range tools {
		out[i] = HostAIToolSchema{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
		}
	}
	return out
}

func encodeHostBreakpoints(bps []ai.CacheBreakpoint) []HostCacheBreakpoint {
	if len(bps) == 0 {
		return nil
	}
	out := make([]HostCacheBreakpoint, len(bps))
	for i, bp := range bps {
		out[i] = HostCacheBreakpoint{
			Position: bp.Position,
			TTL:      bp.TTL,
		}
	}
	return out
}

// inspectMediaSource classifies a MediaPart/ImagePart Source into path,
// inline base64 bytes, and a SHA-256 hex digest.
//   - data:<mime>;base64,<b64>: extracts <b64>, digests decoded bytes.
//   - gs://, https://, http://: remote URI, digests URI bytes (no bytes_b64).
//   - file://<path> or /path or ./path or ../path: sets Path, digests path bytes.
//   - raw base64: sets BytesB64, digests decoded bytes.
func inspectMediaSource(src string) (path string, bytesB64 string, digest string) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", "", ""
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.IndexByte(trimmed, ','); comma > 0 {
			header := trimmed[:comma]
			body := trimmed[comma+1:]
			if strings.Contains(strings.ToLower(header), ";base64") {
				if raw, err := decodeBase64Flexible(body); err == nil {
					sum := sha256.Sum256(raw)
					return "", base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(sum[:])
				}
			}
		}
		sum := sha256.Sum256([]byte(trimmed))
		return "", "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "gs://") || strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		sum := sha256.Sum256([]byte(trimmed))
		return "", "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "file://") {
		p := strings.TrimPrefix(trimmed, "file://")
		sum := sha256.Sum256([]byte(p))
		return p, "", hex.EncodeToString(sum[:])
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "./") || strings.HasPrefix(trimmed, "../") {
		sum := sha256.Sum256([]byte(trimmed))
		return trimmed, "", hex.EncodeToString(sum[:])
	}
	if raw, err := decodeBase64Flexible(trimmed); err == nil {
		sum := sha256.Sum256(raw)
		return "", base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256([]byte(trimmed))
	return "", "", hex.EncodeToString(sum[:])
}

func decodeBase64Flexible(s string) ([]byte, error) {
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		return raw, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

package configdriven

import "github.com/sunholo-data/ailang/internal/config"

// WithFrozenAuthEnvironment captures only this spec's referenced environment
// values, without validation, file reads or network I/O. Missing credentials
// still fail when an authorized AI operation asks for them. Eager providers
// omitting this option retain per-call environment refresh.
func WithFrozenAuthEnvironment() Option {
	return func(p *Provider) {
		captured := make(map[string]string)
		capture := func(name string) {
			if name != "" {
				captured[name] = config.Raw(name)
			}
		}

		capture(p.spec.Auth.Env)
		for _, header := range p.spec.AuthHeaders {
			for _, match := range envInterpolationPattern.Get().FindAllStringSubmatch(header, -1) {
				capture(match[1])
			}
		}

		switch p.spec.Auth.Type {
		case "aws-sigv4":
			for _, name := range []string{
				"AWS_ACCESS_KEY_ID",
				"AWS_SECRET_ACCESS_KEY",
				"AWS_SESSION_TOKEN",
				"AWS_REGION",
				"AWS_DEFAULT_REGION",
				"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI",
				"AWS_CONTAINER_CREDENTIALS_FULL_URI",
				"AWS_CONTAINER_AUTHORIZATION_TOKEN",
				"AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE",
			} {
				capture(name)
			}
			capture(p.spec.Auth.RegionEnv)

		case "token-source":
			if p.spec.Auth.Source == "azure-imds" {
				capture("IDENTITY_ENDPOINT")
				capture("IDENTITY_HEADER")
				capture("AZURE_CLIENT_ID")
				capture(p.spec.Auth.ClientIDEnv)
			}
			for _, header := range p.spec.Auth.TokenHeaders {
				for _, match := range envInterpolationPattern.Get().FindAllStringSubmatch(header, -1) {
					capture(match[1])
				}
			}
		}

		p.envLookup = func(name string) string { return captured[name] }
	}
}

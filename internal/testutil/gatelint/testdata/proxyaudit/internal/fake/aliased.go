package fake

import (
	nethttp "net/http"

	"example.com/proxyaudit/thirdparty"
)

func aliased() nethttp.RoundTripper {
	return &nethttp.Transport{ // finding: aliased import, multi-line, no Proxy
		MaxIdleConns: 1,
	}
}

func aliasedType() *thirdparty.AliasTransport {
	return &thirdparty.AliasTransport{ // finding: cross-package type alias for net/http.Transport
		MaxIdleConns: 2,
	}
}

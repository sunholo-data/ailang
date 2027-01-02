// Package fake is the ProxyAudit known-positive fixture covering all five
// transport construction shapes plus negative controls proving type resolution.
package fake

import (
	"net/http"
	"time"
)

var bare = &http.Transport{} // finding: no Proxy field

func explicitNil() *http.Transport {
	return &http.Transport{ // finding: Proxy: nil
		Proxy:           nil,
		IdleConnTimeout: 90 * time.Second,
	}
}

func clean() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
}

func pinnedProxy() *http.Transport {
	return &http.Transport{Proxy: http.ProxyURL(nil)}
}

// Transport is a local non-http struct (negative control: type resolution must ignore it).
type Transport struct{}

func localTransport() *Transport {
	return &Transport{}
}

package fake

import (
	"net/http"
	nethttp "net/http"

	"example.com/proxyaudit/thirdparty"
)

// Shape 2: new(http.Transport), new(alias), zero-value, conditional Proxy, plus clean & local controls.
func makeNew() *http.Transport                 { return new(http.Transport) }
func makeNewAlias() *thirdparty.AliasTransport { return new(thirdparty.AliasTransport) }
func makeZero() *http.Transport                { var t http.Transport; return &t }
func makeNewConfigured() *http.Transport {
	t := new(http.Transport)
	t.Proxy = http.ProxyFromEnvironment
	return t
}
func makeNewCondProxy(useProxy bool) *http.Transport {
	t := new(http.Transport)
	if useProxy {
		t.Proxy = http.ProxyFromEnvironment
	}
	return t
}
func makeNewLocal() *Transport { return new(Transport) }

// Shape 3: post-construction .Transport = and .Proxy = nil assignments, plus clean & local controls.
func postAssignLit(c *http.Client)    { c.Transport = &http.Transport{} }
func postAssignOpaque(c *http.Client) { c.Transport = thirdparty.ExternalRT() }
func clearProxyOnClone() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return tr
}
func clearProxyOnLit() *http.Transport {
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment}
	tr.Proxy = nil
	return tr
}
func postAssignClean(c *http.Client)   { c.Transport = &http.Transport{Proxy: http.ProxyFromEnvironment} }
func postAssignDefault(c *http.Client) { c.Transport = nil }

type fakeClient struct{ Transport any }

func postAssignLocal(c *fakeClient) { c.Transport = &Transport{} }

// Shape 4: transport-returning factories, plus clean & local controls.
func opaqueTransportFactory() *http.Transport { return thirdparty.ExternalTransport() }
func opaqueRTFactory() http.RoundTripper      { return thirdparty.ExternalRT() }
func cleanCloneFactory() *http.Transport      { return http.DefaultTransport.(*http.Transport).Clone() }
func cleanDefaultRTFactory() http.RoundTripper {
	return http.DefaultTransport
}
func cleanLocalFactory() *Transport { return &Transport{} }

// Shape 5: custom concrete types implementing http.RoundTripper, plus negative controls.
type customRT struct{}

func (*customRT) RoundTrip(*http.Request) (*http.Response, error) { return nil, nil }

type valueRT struct{}

func (valueRT) RoundTrip(*nethttp.Request) (*nethttp.Response, error) { return nil, nil }

type embeddedRT struct{ *http.Transport }

type wrongSigRT struct{}

func (*wrongSigRT) RoundTrip(int) int { return 0 }

type rtInterface interface{ http.RoundTripper }

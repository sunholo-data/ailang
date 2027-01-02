package dotfake

import . "net/http"

func dotImportLit() *Transport {
	return &Transport{} // finding: dot-imported net/http.Transport without Proxy
}

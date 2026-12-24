package effects

import (
	"net/http"
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestResponseHeadersAreSortedByName(t *testing.T) {
	headers := http.Header{"Set-Cookie": {"b=2", "a=1"}, "Date": {"d"}, "Etag": {"e"}, "Age": {"1"}, "Via": {"v"}, "Vary": {"x"}}
	want := []string{"Age=1", "Date=d", "Etag=e", "Set-Cookie=b=2", "Set-Cookie=a=1", "Vary=x", "Via=v"}
	for range 20 {
		var got []string
		for _, e := range makeHeadersList(headers).Elements {
			f := e.(*eval.RecordValue).Fields
			got = append(got, f["name"].(*eval.StringValue).Value+"="+f["value"].(*eval.StringValue).Value)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

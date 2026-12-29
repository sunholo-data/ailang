package strutil

import (
	"os"
	"regexp"
	"strings"
	"sync"
)

// LazyRegexp is a pattern that is compiled when it is first used. Every start
// of the program pays for a regexp.MustCompile in a package variable, and most
// runs use none of them.
type LazyRegexp struct {
	compiled func() *regexp.Regexp
}

// inTest makes a wrong pattern fail in the tests of its package, also if no
// test uses it.
var inTest = len(os.Args) > 0 && strings.HasSuffix(strings.TrimSuffix(os.Args[0], ".exe"), ".test")

// NewLazyRegexp takes the pattern of a package variable. The first use panics
// if the pattern is wrong.
func NewLazyRegexp(pattern string) LazyRegexp {
	re := LazyRegexp{sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(pattern) })}
	if inTest {
		re.compiled()
	}
	return re
}

// Get is the compiled pattern. It is safe for concurrent use.
func (re LazyRegexp) Get() *regexp.Regexp { return re.compiled() }

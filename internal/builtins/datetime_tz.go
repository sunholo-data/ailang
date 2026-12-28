package builtins

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // embed IANA timezone DB for deterministic cross-host behavior

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	registerDtFormatWith()
	registerDtParseFormat()
	registerDtFormatInTimezone()
	registerDtTzOffsetMs()
	registerDtTzAbbrev()
	registerDtLocalComponentsInTz()
	registerDtParseInTimezone()
}

var (
	dtLocCache sync.Map // string -> *time.Location

	dtWeekdaysFull = [...]string{
		"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday",
	}
	dtWeekdaysShort = [...]string{
		"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat",
	}
	dtMonthsFull = [...]string{
		"", "January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}
	dtMonthsShort = [...]string{
		"", "Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
)

// LoadIANALocation loads a deterministic IANA timezone location from the
// embedded tzdata database. Empty names and "Local" are rejected so pure
// datetime functions never consult the host OS timezone.
func LoadIANALocation(tzName string) (*time.Location, error) {
	if tzName == "" {
		return nil, fmt.Errorf("invalid timezone: empty timezone name")
	}
	if tzName == "Local" {
		return nil, fmt.Errorf("invalid timezone %q: host-dependent Local timezone is disallowed; use an explicit IANA name (e.g. \"UTC\")", tzName)
	}
	if tzName == "UTC" {
		return time.UTC, nil
	}
	if cached, ok := dtLocCache.Load(tzName); ok {
		return cached.(*time.Location), nil
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q: %w", tzName, err)
	}
	dtLocCache.Store(tzName, loc)
	return loc, nil
}

// LocalComponents holds wall-clock components and UTC offset for an instant in a timezone.
type LocalComponents struct {
	Year     int
	Month    int
	Day      int
	Hour     int
	Minute   int
	Second   int
	OffsetMs int
}

// FormatDatetimeWith formats a UTC Unix millisecond timestamp using strftime directives.
func FormatDatetimeWith(tsMs int64, pattern string) (string, error) {
	return formatTimeStrftime(time.UnixMilli(tsMs).UTC(), pattern)
}

// FormatDatetimeInTz formats a UTC Unix millisecond timestamp in the given IANA timezone.
func FormatDatetimeInTz(tsMs int64, tzName, pattern string) (string, error) {
	loc, err := LoadIANALocation(tzName)
	if err != nil {
		return "", err
	}
	return formatTimeStrftime(time.UnixMilli(tsMs).In(loc), pattern)
}

// DatetimeTzOffsetMs returns the UTC offset in milliseconds at instant tsMs in tzName.
func DatetimeTzOffsetMs(tsMs int64, tzName string) (int, error) {
	loc, err := LoadIANALocation(tzName)
	if err != nil {
		return 0, err
	}
	_, offsetSec := time.UnixMilli(tsMs).In(loc).Zone()
	return offsetSec * 1000, nil
}

// DatetimeTzAbbrev returns the timezone abbreviation (e.g. "EST", "EDT", "CET", "CEST") at tsMs.
func DatetimeTzAbbrev(tsMs int64, tzName string) (string, error) {
	loc, err := LoadIANALocation(tzName)
	if err != nil {
		return "", err
	}
	name, _ := time.UnixMilli(tsMs).In(loc).Zone()
	return name, nil
}

// DatetimeLocalComponentsInTz returns local wall-clock components and offsetMs at tsMs in tzName.
func DatetimeLocalComponentsInTz(tsMs int64, tzName string) (LocalComponents, error) {
	loc, err := LoadIANALocation(tzName)
	if err != nil {
		return LocalComponents{}, err
	}
	t := time.UnixMilli(tsMs).In(loc)
	_, offsetSec := t.Zone()
	return LocalComponents{
		Year:     t.Year(),
		Month:    int(t.Month()),
		Day:      t.Day(),
		Hour:     t.Hour(),
		Minute:   t.Minute(),
		Second:   t.Second(),
		OffsetMs: offsetSec * 1000,
	}, nil
}

// ParseDatetimeFormat parses input using strftime directives in UTC and returns Unix milliseconds.
func ParseDatetimeFormat(input, pattern string) (int64, error) {
	return parseTimeStrftime(input, pattern, time.UTC)
}

// ParseDatetimeInTz parses input using strftime directives in tzName and returns UTC Unix milliseconds.
func ParseDatetimeInTz(input, pattern, tzName string) (int64, error) {
	loc, err := LoadIANALocation(tzName)
	if err != nil {
		return 0, err
	}
	return parseTimeStrftime(input, pattern, loc)
}

func formatTimeStrftime(t time.Time, pattern string) (string, error) {
	var b strings.Builder
	b.Grow(len(pattern) + 16)

	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '%' {
			b.WriteByte(pattern[i])
			continue
		}
		if i+1 >= len(pattern) {
			return "", fmt.Errorf("invalid format pattern: trailing '%%'")
		}
		i++
		switch pattern[i] {
		case '%':
			b.WriteByte('%')
		case 'Y':
			y := t.Year()
			if y < 0 {
				fmt.Fprintf(&b, "-%04d", -y)
			} else {
				fmt.Fprintf(&b, "%04d", y)
			}
		case 'm':
			fmt.Fprintf(&b, "%02d", int(t.Month()))
		case 'd':
			fmt.Fprintf(&b, "%02d", t.Day())
		case 'H':
			fmt.Fprintf(&b, "%02d", t.Hour())
		case 'M':
			fmt.Fprintf(&b, "%02d", t.Minute())
		case 'S':
			fmt.Fprintf(&b, "%02d", t.Second())
		case 'f':
			fmt.Fprintf(&b, "%06d", t.Nanosecond()/1000)
		case 'Z':
			name, _ := t.Zone()
			b.WriteString(name)
		case 'z':
			_, offsetSec := t.Zone()
			sign := byte('+')
			if offsetSec < 0 {
				sign = '-'
				offsetSec = -offsetSec
			}
			hours := offsetSec / 3600
			mins := (offsetSec % 3600) / 60
			fmt.Fprintf(&b, "%c%02d%02d", sign, hours, mins)
		case 'A':
			b.WriteString(dtWeekdaysFull[t.Weekday()])
		case 'a':
			b.WriteString(dtWeekdaysShort[t.Weekday()])
		case 'B':
			b.WriteString(dtMonthsFull[t.Month()])
		case 'b':
			b.WriteString(dtMonthsShort[t.Month()])
		default:
			return "", fmt.Errorf("unsupported format directive: %%%c", pattern[i])
		}
	}
	return b.String(), nil
}

func parseDigits(s string, pos, count int) (int, int, error) {
	if pos+count > len(s) {
		return 0, pos, fmt.Errorf("expected %d digits at offset %d", count, pos)
	}
	val := 0
	for i := 0; i < count; i++ {
		c := s[pos+i]
		if c < '0' || c > '9' {
			return 0, pos, fmt.Errorf("expected digit at offset %d, got %q", pos+i, c)
		}
		val = val*10 + int(c-'0')
	}
	return val, pos + count, nil
}

func matchNames(s string, pos int, names []string, startIdx int) (int, int, error) {
	bestIdx := -1
	bestLen := 0
	for i := startIdx; i < len(names); i++ {
		name := names[i]
		if len(name) > bestLen && strings.HasPrefix(s[pos:], name) {
			bestIdx = i
			bestLen = len(name)
		}
	}
	if bestIdx < 0 {
		return 0, pos, fmt.Errorf("unrecognized name at offset %d", pos)
	}
	return bestIdx, pos + bestLen, nil
}

func parseZoneOffset(s string, pos int) (int, int, error) {
	if pos >= len(s) {
		return 0, pos, fmt.Errorf("expected timezone offset at offset %d", pos)
	}
	if s[pos] == 'Z' || s[pos] == 'z' {
		return 0, pos + 1, nil
	}
	if s[pos] != '+' && s[pos] != '-' {
		return 0, pos, fmt.Errorf("expected timezone offset sign (+/- or Z) at offset %d, got %q", pos, s[pos])
	}
	sign := 1
	if s[pos] == '-' {
		sign = -1
	}
	p := pos + 1
	hh, p, err := parseDigits(s, p, 2)
	if err != nil {
		return 0, pos, fmt.Errorf("invalid timezone offset hour at offset %d", pos)
	}
	if p < len(s) && s[p] == ':' {
		p++
	}
	mm, p, err := parseDigits(s, p, 2)
	if err != nil {
		return 0, pos, fmt.Errorf("invalid timezone offset minute at offset %d", pos)
	}
	if hh > 23 || mm > 59 {
		return 0, pos, fmt.Errorf("timezone offset out of range: %s", s[pos:p])
	}
	return sign * (hh*3600 + mm*60), p, nil
}

func isZoneTokenByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
		(c >= '0' && c <= '9') || c == '_' || c == '/' || c == '+' || c == '-'
}

func parseTimeStrftime(input, pattern string, defaultLoc *time.Location) (int64, error) {
	if pattern == "" {
		return 0, fmt.Errorf("invalid format pattern: empty pattern")
	}

	year := 1970
	month := 1
	day := 1
	hour := 0
	minute := 0
	second := 0
	nsec := 0

	hasMonth := false
	hasWeekday := false
	wantWeekday := time.Sunday
	hasOffset := false
	offsetSec := 0
	hasZoneToken := false
	zoneToken := ""

	inPos := 0
	for patPos := 0; patPos < len(pattern); patPos++ {
		if pattern[patPos] != '%' {
			if inPos >= len(input) || input[inPos] != pattern[patPos] {
				return 0, fmt.Errorf("input does not match literal %q at offset %d", pattern[patPos], inPos)
			}
			inPos++
			continue
		}
		if patPos+1 >= len(pattern) {
			return 0, fmt.Errorf("invalid format pattern: trailing '%%'")
		}
		patPos++
		dir := pattern[patPos]
		switch dir {
		case '%':
			if inPos >= len(input) || input[inPos] != '%' {
				return 0, fmt.Errorf("expected '%%' at offset %d", inPos)
			}
			inPos++
		case 'Y':
			v, next, err := parseDigits(input, inPos, 4)
			if err != nil {
				return 0, fmt.Errorf("invalid %%Y: %w", err)
			}
			year = v
			inPos = next
		case 'm':
			v, next, err := parseDigits(input, inPos, 2)
			if err != nil {
				return 0, fmt.Errorf("invalid %%m: %w", err)
			}
			if v < 1 || v > 12 {
				return 0, fmt.Errorf("month out of range: %02d", v)
			}
			if hasMonth && month != v {
				return 0, fmt.Errorf("conflicting month values: %d vs %d", month, v)
			}
			month = v
			hasMonth = true
			inPos = next
		case 'd':
			v, next, err := parseDigits(input, inPos, 2)
			if err != nil {
				return 0, fmt.Errorf("invalid %%d: %w", err)
			}
			if v < 1 || v > 31 {
				return 0, fmt.Errorf("day out of range: %02d", v)
			}
			day = v
			inPos = next
		case 'H':
			v, next, err := parseDigits(input, inPos, 2)
			if err != nil {
				return 0, fmt.Errorf("invalid %%H: %w", err)
			}
			if v > 23 {
				return 0, fmt.Errorf("hour out of range: %02d", v)
			}
			hour = v
			inPos = next
		case 'M':
			v, next, err := parseDigits(input, inPos, 2)
			if err != nil {
				return 0, fmt.Errorf("invalid %%M: %w", err)
			}
			if v > 59 {
				return 0, fmt.Errorf("minute out of range: %02d", v)
			}
			minute = v
			inPos = next
		case 'S':
			v, next, err := parseDigits(input, inPos, 2)
			if err != nil {
				return 0, fmt.Errorf("invalid %%S: %w", err)
			}
			if v > 59 {
				return 0, fmt.Errorf("second out of range: %02d", v)
			}
			second = v
			inPos = next
		case 'f':
			start := inPos
			for inPos < len(input) && inPos-start < 6 && input[inPos] >= '0' && input[inPos] <= '9' {
				inPos++
			}
			nDigits := inPos - start
			if nDigits == 0 {
				return 0, fmt.Errorf("invalid %%f: expected 1-6 digits at offset %d", start)
			}
			frac, err := strconv.Atoi(input[start:inPos])
			if err != nil {
				return 0, fmt.Errorf("invalid %%f: %w", err)
			}
			for k := nDigits; k < 6; k++ {
				frac *= 10
			}
			nsec = frac * 1000
		case 'z':
			off, next, err := parseZoneOffset(input, inPos)
			if err != nil {
				return 0, fmt.Errorf("invalid %%z: %w", err)
			}
			offsetSec = off
			hasOffset = true
			inPos = next
		case 'Z':
			start := inPos
			for inPos < len(input) && isZoneTokenByte(input[inPos]) {
				inPos++
			}
			if inPos == start {
				return 0, fmt.Errorf("invalid %%Z: expected timezone name at offset %d", start)
			}
			zoneToken = input[start:inPos]
			hasZoneToken = true
		case 'A':
			idx, next, err := matchNames(input, inPos, dtWeekdaysFull[:], 0)
			if err != nil {
				return 0, fmt.Errorf("invalid %%A: %w", err)
			}
			wantWeekday = time.Weekday(idx)
			hasWeekday = true
			inPos = next
		case 'a':
			idx, next, err := matchNames(input, inPos, dtWeekdaysShort[:], 0)
			if err != nil {
				return 0, fmt.Errorf("invalid %%a: %w", err)
			}
			wantWeekday = time.Weekday(idx)
			hasWeekday = true
			inPos = next
		case 'B':
			idx, next, err := matchNames(input, inPos, dtMonthsFull[:], 1)
			if err != nil {
				return 0, fmt.Errorf("invalid %%B: %w", err)
			}
			if hasMonth && month != idx {
				return 0, fmt.Errorf("conflicting month values: %d vs %s", month, dtMonthsFull[idx])
			}
			month = idx
			hasMonth = true
			inPos = next
		case 'b':
			idx, next, err := matchNames(input, inPos, dtMonthsShort[:], 1)
			if err != nil {
				return 0, fmt.Errorf("invalid %%b: %w", err)
			}
			if hasMonth && month != idx {
				return 0, fmt.Errorf("conflicting month values: %d vs %s", month, dtMonthsShort[idx])
			}
			month = idx
			hasMonth = true
			inPos = next
		default:
			return 0, fmt.Errorf("unsupported format directive: %%%c", dir)
		}
	}

	if inPos != len(input) {
		return 0, fmt.Errorf("trailing input at offset %d: %q", inPos, input[inPos:])
	}

	loc := defaultLoc
	if hasOffset {
		loc = time.FixedZone("", offsetSec)
	} else if hasZoneToken {
		switch zoneToken {
		case "UTC", "GMT", "Z":
			loc = time.UTC
		default:
			// Accept if it matches defaultLoc's zone name at the constructed local time.
			probe := time.Date(year, time.Month(month), day, hour, minute, second, nsec, defaultLoc)
			zname, _ := probe.Zone()
			if zoneToken != zname {
				return 0, fmt.Errorf("unsupported or mismatched timezone abbreviation %q (expected %q)", zoneToken, zname)
			}
		}
	}

	t := time.Date(year, time.Month(month), day, hour, minute, second, nsec, loc)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return 0, fmt.Errorf("invalid calendar date: %04d-%02d-%02d", year, month, day)
	}
	if hasWeekday && t.Weekday() != wantWeekday {
		return 0, fmt.Errorf("weekday mismatch: %04d-%02d-%02d is %s, not %s",
			year, month, day, dtWeekdaysFull[t.Weekday()], dtWeekdaysFull[wantWeekday])
	}
	return t.UTC().UnixMilli(), nil
}

// =============================================================================
// Builtin registrations
// =============================================================================

func makeDtFormatWithType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Int(), T.String()).Returns(T.App("Result", T.String(), T.String())).Build()
}

func makeDtParseFormatType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).Returns(T.App("Result", T.Int(), T.String())).Build()
}

func makeDtFormatInTimezoneType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Int(), T.String(), T.String()).Returns(T.App("Result", T.String(), T.String())).Build()
}

func makeDtTzOffsetMsType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Int(), T.String()).Returns(T.App("Result", T.Int(), T.String())).Build()
}

func makeDtTzAbbrevType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Int(), T.String()).Returns(T.App("Result", T.String(), T.String())).Build()
}

func makeDtLocalComponentsInTzType() types.Type {
	T := types.NewBuilder()
	rec := T.Record(
		types.Field("year", T.Int()),
		types.Field("month", T.Int()),
		types.Field("day", T.Int()),
		types.Field("hour", T.Int()),
		types.Field("minute", T.Int()),
		types.Field("second", T.Int()),
		types.Field("offsetMs", T.Int()),
	)
	return T.Func(T.Int(), T.String()).Returns(T.App("Result", rec, T.String())).Build()
}

func makeDtParseInTimezoneType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String(), T.String()).Returns(T.App("Result", T.Int(), T.String())).Build()
}

func registerDtFormatWith() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_formatWith",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtFormatWithType,
		Impl:    dtFormatWithImpl,
		Metadata: &BuiltinMetadata{
			Description: "Format a UTC Unix millisecond timestamp using strftime directives",
			Params: []ParamDoc{
				{Name: "tsMs", Description: "Unix timestamp in milliseconds (UTC)"},
				{Name: "pattern", Description: "Format pattern (%Y, %m, %d, %H, %M, %S, %f, %Z, %z, %A, %a, %B, %b, %%)"},
			},
			Returns:   "Result[string, string]: formatted string or error on invalid pattern",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "format", "strftime", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_formatWith builtin: " + err.Error())
	}
}

func dtFormatWithImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	ts := int64(args[0].(*eval.IntValue).Value)
	pattern := args[1].(*eval.StringValue).Value
	out, err := FormatDatetimeWith(ts, pattern)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.StringValue{Value: out}), nil
}

func registerDtParseFormat() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_parseFormat",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtParseFormatType,
		Impl:    dtParseFormatImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse a timestamp string in UTC using strftime directives",
			Params: []ParamDoc{
				{Name: "input", Description: "Formatted date/time string"},
				{Name: "pattern", Description: "Format pattern (%Y, %m, %d, %H, %M, %S, %f, %Z, %z, %A, %a, %B, %b, %%)"},
			},
			Returns:   "Result[int, string]: Unix timestamp in milliseconds (UTC) or parse error",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "parse", "strptime", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_parseFormat builtin: " + err.Error())
	}
}

func dtParseFormatImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	input := args[0].(*eval.StringValue).Value
	pattern := args[1].(*eval.StringValue).Value
	ts, err := ParseDatetimeFormat(input, pattern)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.IntValue{Value: int(ts)}), nil
}

func registerDtFormatInTimezone() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_formatInTimezone",
		NumArgs: 3,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtFormatInTimezoneType,
		Impl:    dtFormatInTimezoneImpl,
		Metadata: &BuiltinMetadata{
			Description: "Format a UTC Unix millisecond timestamp in an IANA timezone using strftime directives",
			Params: []ParamDoc{
				{Name: "tsMs", Description: "Unix timestamp in milliseconds (UTC)"},
				{Name: "tzName", Description: "IANA timezone name (e.g. \"America/New_York\", \"Europe/Copenhagen\", \"UTC\")"},
				{Name: "pattern", Description: "Format pattern (%Y, %m, %d, %H, %M, %S, %f, %Z, %z, %A, %a, %B, %b, %%)"},
			},
			Returns:   "Result[string, string]: formatted string or error on invalid timezone/pattern",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "timezone", "iana", "format", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_formatInTimezone builtin: " + err.Error())
	}
}

func dtFormatInTimezoneImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	ts := int64(args[0].(*eval.IntValue).Value)
	tzName := args[1].(*eval.StringValue).Value
	pattern := args[2].(*eval.StringValue).Value
	out, err := FormatDatetimeInTz(ts, tzName, pattern)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.StringValue{Value: out}), nil
}

func registerDtTzOffsetMs() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_tzOffsetMs",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtTzOffsetMsType,
		Impl:    dtTzOffsetMsImpl,
		Metadata: &BuiltinMetadata{
			Description: "Return the DST-aware UTC offset in milliseconds for an instant in an IANA timezone",
			Params: []ParamDoc{
				{Name: "tsMs", Description: "Unix timestamp in milliseconds (UTC)"},
				{Name: "tzName", Description: "IANA timezone name"},
			},
			Returns:   "Result[int, string]: UTC offset in milliseconds (east positive, west negative)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "timezone", "iana", "offset", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_tzOffsetMs builtin: " + err.Error())
	}
}

func dtTzOffsetMsImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	ts := int64(args[0].(*eval.IntValue).Value)
	tzName := args[1].(*eval.StringValue).Value
	off, err := DatetimeTzOffsetMs(ts, tzName)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.IntValue{Value: off}), nil
}

func registerDtTzAbbrev() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_tzAbbrev",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtTzAbbrevType,
		Impl:    dtTzAbbrevImpl,
		Metadata: &BuiltinMetadata{
			Description: "Return the timezone abbreviation (e.g. EST, EDT, CET, CEST) for an instant in an IANA timezone",
			Params: []ParamDoc{
				{Name: "tsMs", Description: "Unix timestamp in milliseconds (UTC)"},
				{Name: "tzName", Description: "IANA timezone name"},
			},
			Returns:   "Result[string, string]: timezone abbreviation",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "timezone", "iana", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_tzAbbrev builtin: " + err.Error())
	}
}

func dtTzAbbrevImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	ts := int64(args[0].(*eval.IntValue).Value)
	tzName := args[1].(*eval.StringValue).Value
	abbrev, err := DatetimeTzAbbrev(ts, tzName)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.StringValue{Value: abbrev}), nil
}

func registerDtLocalComponentsInTz() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_localComponentsInTz",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtLocalComponentsInTzType,
		Impl:    dtLocalComponentsInTzImpl,
		Metadata: &BuiltinMetadata{
			Description: "Extract local wall-clock components and UTC offsetMs for an instant in an IANA timezone",
			Params: []ParamDoc{
				{Name: "tsMs", Description: "Unix timestamp in milliseconds (UTC)"},
				{Name: "tzName", Description: "IANA timezone name"},
			},
			Returns:   "Result[{ year: int, month: int, day: int, hour: int, minute: int, second: int, offsetMs: int }, string]",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "timezone", "iana", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_localComponentsInTz builtin: " + err.Error())
	}
}

func dtLocalComponentsInTzImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	ts := int64(args[0].(*eval.IntValue).Value)
	tzName := args[1].(*eval.StringValue).Value
	c, err := DatetimeLocalComponentsInTz(ts, tzName)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	rec := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"year":     &eval.IntValue{Value: c.Year},
			"month":    &eval.IntValue{Value: c.Month},
			"day":      &eval.IntValue{Value: c.Day},
			"hour":     &eval.IntValue{Value: c.Hour},
			"minute":   &eval.IntValue{Value: c.Minute},
			"second":   &eval.IntValue{Value: c.Second},
			"offsetMs": &eval.IntValue{Value: c.OffsetMs},
		},
	}
	return wrapOk(rec), nil
}

func registerDtParseInTimezone() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/datetime",
		Name:    "_dt_parseInTimezone",
		NumArgs: 3,
		IsPure:  true,
		Effect:  "",
		Type:    makeDtParseInTimezoneType,
		Impl:    dtParseInTimezoneImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse a timestamp string interpreted in an IANA timezone using strftime directives",
			Params: []ParamDoc{
				{Name: "input", Description: "Formatted date/time string"},
				{Name: "pattern", Description: "Format pattern (%Y, %m, %d, %H, %M, %S, %f, %Z, %z, %A, %a, %B, %b, %%)"},
				{Name: "tzName", Description: "IANA timezone name"},
			},
			Returns:   "Result[int, string]: Unix timestamp in milliseconds (UTC) or parse error",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"datetime", "timezone", "iana", "parse", "strptime", "pure"},
			Category:  "datetime",
		},
	})
	if err != nil {
		panic("failed to register _dt_parseInTimezone builtin: " + err.Error())
	}
}

func dtParseInTimezoneImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	input := args[0].(*eval.StringValue).Value
	pattern := args[1].(*eval.StringValue).Value
	tzName := args[2].(*eval.StringValue).Value
	ts, err := ParseDatetimeInTz(input, pattern, tzName)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.IntValue{Value: int(ts)}), nil
}

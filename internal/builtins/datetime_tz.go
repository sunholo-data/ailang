package builtins

import (
	"fmt"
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

var dtLocCache sync.Map // string -> *time.Location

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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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
			Since:     "v1.7.0",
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

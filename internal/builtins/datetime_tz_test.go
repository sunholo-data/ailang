package builtins

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/effects/testctx"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestDatetimeTzRegisteredAndPure(t *testing.T) {
	names := []string{
		"_dt_formatWith",
		"_dt_parseFormat",
		"_dt_formatInTimezone",
		"_dt_tzOffsetMs",
		"_dt_tzAbbrev",
		"_dt_localComponentsInTz",
		"_dt_parseInTimezone",
	}
	for _, name := range names {
		spec, ok := GetSpec(name)
		require.True(t, ok, "builtin %s not registered", name)
		assert.True(t, spec.IsPure, "%s must be pure", name)
		assert.Equal(t, "", spec.Effect, "%s must have empty effect", name)
		assert.Equal(t, "std/datetime", spec.Module)
		require.NotNil(t, spec.Metadata)
		assert.Equal(t, "v1.8.0", spec.Metadata.Since)
		assert.Equal(t, StabilityExperimental, spec.Metadata.Stability)
	}
}

func TestDatetimeTzFormatWith(t *testing.T) {
	spec, _ := GetSpec("_dt_formatWith")
	ctx := testctx.NewMockEffContext()

	// 2024-07-04 15:08:09.123 UTC (Thursday)
	ts := time.Date(2024, 7, 4, 15, 8, 9, 123_000_000, time.UTC).UnixMilli()

	tests := []struct {
		pattern string
		want    string
	}{
		{"%Y-%m-%d %H:%M:%S", "2024-07-04 15:08:09"},
		{"%Y-%m-%dT%H:%M:%S.%f%Z", "2024-07-04T15:08:09.123000UTC"},
		{"%a, %d %b %Y %H:%M:%S %z", "Thu, 04 Jul 2024 15:08:09 +0000"},
		{"%A %B %d 100%%", "Thursday July 04 100%"},
		{"", ""},
	}
	for _, tc := range tests {
		res, err := spec.Impl(ctx.EffContext, []eval.Value{
			&eval.IntValue{Value: int(ts)},
			&eval.StringValue{Value: tc.pattern},
		})
		require.NoError(t, err)
		got := unwrapResultOk(t, res).(*eval.StringValue).Value
		assert.Equal(t, tc.want, got, "pattern=%q", tc.pattern)
	}

	// Unknown directive and trailing '%'
	for _, bad := range []string{"%Q", "2024-%", "%Y-%x"} {
		res, err := spec.Impl(ctx.EffContext, []eval.Value{
			&eval.IntValue{Value: int(ts)},
			&eval.StringValue{Value: bad},
		})
		require.NoError(t, err)
		_ = unwrapResultErr(t, res)
	}
}

func TestDatetimeTzParseFormat(t *testing.T) {
	spec, _ := GetSpec("_dt_parseFormat")
	ctx := testctx.NewMockEffContext()

	// Exact round-trip with microseconds (truncated to ms by UnixMilli)
	want := time.Date(2024, 7, 4, 15, 8, 9, 123_000_000, time.UTC).UnixMilli()
	res, err := spec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "Thu, 04 Jul 2024 15:08:09.123 +0000"},
		&eval.StringValue{Value: "%a, %d %b %Y %H:%M:%S.%f %z"},
	})
	require.NoError(t, err)
	assert.Equal(t, want, int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	// Literal text containing Go reference-date digits "2006" must match literally.
	res, err = spec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "y=2006 d=2024-02-29"},
		&eval.StringValue{Value: "y=2006 d=%Y-%m-%d"},
	})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC).UnixMilli(),
		int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	// Explicit %z offset overrides UTC
	res, err = spec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "2024-01-15T10:00:00-05:00"},
		&eval.StringValue{Value: "%Y-%m-%dT%H:%M:%S%z"},
	})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 15, 15, 0, 0, 0, time.UTC).UnixMilli(),
		int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	// Full month/weekday names and literal %%
	res, err = spec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "Monday January 01 2024 50%"},
		&eval.StringValue{Value: "%A %B %d %Y 50%%"},
	})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
		int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	// Error cases
	errCases := []struct {
		input, pattern string
	}{
		{"2024-02-30", "%Y-%m-%d"},            // invalid calendar date
		{"2023-02-29", "%Y-%m-%d"},            // non-leap year
		{"Tuesday 2024-01-01", "%A %Y-%m-%d"}, // weekday mismatch (was Monday)
		{"01 February", "%m %B"},              // conflicting month
		{"2024-01-01 extra", "%Y-%m-%d"},      // trailing input
		{"", ""},                              // empty pattern
		{"2024", "%Y%"},                       // trailing %
	}
	for _, tc := range errCases {
		res, err := spec.Impl(ctx.EffContext, []eval.Value{
			&eval.StringValue{Value: tc.input},
			&eval.StringValue{Value: tc.pattern},
		})
		require.NoError(t, err)
		msg := unwrapResultErr(t, res)
		assert.NotEmpty(t, msg, "input=%q pattern=%q", tc.input, tc.pattern)
	}
}

func TestDatetimeTzDSTAndIANAComponents(t *testing.T) {
	fmtSpec, _ := GetSpec("_dt_formatInTimezone")
	offSpec, _ := GetSpec("_dt_tzOffsetMs")
	abbSpec, _ := GetSpec("_dt_tzAbbrev")
	compSpec, _ := GetSpec("_dt_localComponentsInTz")
	parseSpec, _ := GetSpec("_dt_parseInTimezone")
	ctx := testctx.NewMockEffContext()

	jan := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC).UnixMilli()
	jul := time.Date(2024, 7, 15, 12, 0, 0, 0, time.UTC).UnixMilli()

	// America/New_York winter (EST, -05:00) vs summer (EDT, -04:00)
	res, _ := offSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jan)}, &eval.StringValue{Value: "America/New_York"}})
	assert.Equal(t, -5*3600*1000, unwrapResultOk(t, res).(*eval.IntValue).Value)
	res, _ = abbSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jan)}, &eval.StringValue{Value: "America/New_York"}})
	assert.Equal(t, "EST", unwrapResultOk(t, res).(*eval.StringValue).Value)

	res, _ = offSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jul)}, &eval.StringValue{Value: "America/New_York"}})
	assert.Equal(t, -4*3600*1000, unwrapResultOk(t, res).(*eval.IntValue).Value)
	res, _ = abbSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jul)}, &eval.StringValue{Value: "America/New_York"}})
	assert.Equal(t, "EDT", unwrapResultOk(t, res).(*eval.StringValue).Value)

	// Europe/Copenhagen winter (CET, +01:00) vs summer (CEST, +02:00)
	res, _ = offSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jan)}, &eval.StringValue{Value: "Europe/Copenhagen"}})
	assert.Equal(t, 1*3600*1000, unwrapResultOk(t, res).(*eval.IntValue).Value)
	res, _ = abbSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jan)}, &eval.StringValue{Value: "Europe/Copenhagen"}})
	assert.Equal(t, "CET", unwrapResultOk(t, res).(*eval.StringValue).Value)

	res, _ = offSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jul)}, &eval.StringValue{Value: "Europe/Copenhagen"}})
	assert.Equal(t, 2*3600*1000, unwrapResultOk(t, res).(*eval.IntValue).Value)
	res, _ = abbSpec.Impl(ctx.EffContext, []eval.Value{&eval.IntValue{Value: int(jul)}, &eval.StringValue{Value: "Europe/Copenhagen"}})
	assert.Equal(t, "CEST", unwrapResultOk(t, res).(*eval.StringValue).Value)

	// formatInTimezone
	res, _ = fmtSpec.Impl(ctx.EffContext, []eval.Value{
		&eval.IntValue{Value: int(jul)},
		&eval.StringValue{Value: "America/New_York"},
		&eval.StringValue{Value: "%Y-%m-%d %H:%M:%S %Z %z"},
	})
	assert.Equal(t, "2024-07-15 08:00:00 EDT -0400", unwrapResultOk(t, res).(*eval.StringValue).Value)

	// Non-whole-hour timezone (Asia/Kolkata +05:30)
	res, _ = fmtSpec.Impl(ctx.EffContext, []eval.Value{
		&eval.IntValue{Value: int(jan)},
		&eval.StringValue{Value: "Asia/Kolkata"},
		&eval.StringValue{Value: "%Y-%m-%d %H:%M %z"},
	})
	assert.Equal(t, "2024-01-15 17:30 +0530", unwrapResultOk(t, res).(*eval.StringValue).Value)

	// localComponentsInTz
	res, _ = compSpec.Impl(ctx.EffContext, []eval.Value{
		&eval.IntValue{Value: int(jul)},
		&eval.StringValue{Value: "Europe/Copenhagen"},
	})
	rec := unwrapResultOk(t, res).(*eval.RecordValue)
	assert.Equal(t, 2024, rec.Fields["year"].(*eval.IntValue).Value)
	assert.Equal(t, 7, rec.Fields["month"].(*eval.IntValue).Value)
	assert.Equal(t, 15, rec.Fields["day"].(*eval.IntValue).Value)
	assert.Equal(t, 14, rec.Fields["hour"].(*eval.IntValue).Value)
	assert.Equal(t, 0, rec.Fields["minute"].(*eval.IntValue).Value)
	assert.Equal(t, 0, rec.Fields["second"].(*eval.IntValue).Value)
	assert.Equal(t, 7200000, rec.Fields["offsetMs"].(*eval.IntValue).Value)

	// parseInTimezone (winter & summer round-trip)
	res, _ = parseSpec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "2024-01-15 07:00:00"},
		&eval.StringValue{Value: "%Y-%m-%d %H:%M:%S"},
		&eval.StringValue{Value: "America/New_York"},
	})
	assert.Equal(t, jan, int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	res, _ = parseSpec.Impl(ctx.EffContext, []eval.Value{
		&eval.StringValue{Value: "2024-07-15 08:00:00"},
		&eval.StringValue{Value: "%Y-%m-%d %H:%M:%S"},
		&eval.StringValue{Value: "America/New_York"},
	})
	assert.Equal(t, jul, int64(unwrapResultOk(t, res).(*eval.IntValue).Value))

	// Reject "", "Local", and unknown timezones
	for _, badTz := range []string{"", "Local", "Mars/Olympus_Mons"} {
		res, err := offSpec.Impl(ctx.EffContext, []eval.Value{
			&eval.IntValue{Value: int(jan)},
			&eval.StringValue{Value: badTz},
		})
		require.NoError(t, err)
		assert.Contains(t, unwrapResultErr(t, res), "timezone", "tz=%q", badTz)
	}
}

// TestParseInTimezoneClockChanges pins one rule for every zone (RFC 5545 section
// 3.3.5). Before it, a skipped time moved forward in Copenhagen, backward in New
// York, and was refused in Sao Paulo, where moving backward left the calendar day.
func TestParseInTimezoneClockChanges(t *testing.T) {
	cases := []struct {
		name, local, tz, wantUTC string
	}{
		{"skipped, east", "2024-03-31 02:30:00", "Europe/Copenhagen", "2024-03-31T01:30:00Z"},
		{"skipped, west", "2024-03-10 02:30:00", "America/New_York", "2024-03-10T07:30:00Z"},
		{"skipped midnight, west", "2001-10-14 00:00:00", "America/Sao_Paulo", "2001-10-14T03:00:00Z"},
		{"skipped midnight, east", "2019-03-31 00:00:00", "Asia/Beirut", "2019-03-30T22:00:00Z"},
		{"skipped, 30 minute change", "2024-10-06 02:15:00", "Australia/Lord_Howe", "2024-10-05T15:45:00Z"},
		{"skipped whole day", "2011-12-30 10:00:00", "Pacific/Apia", "2011-12-30T20:00:00Z"},
		{"repeated, east", "2024-10-27 02:30:00", "Europe/Copenhagen", "2024-10-27T00:30:00Z"},
		{"repeated, west", "2024-11-03 01:30:00", "America/New_York", "2024-11-03T05:30:00Z"},
		{"gap edge, last before", "2024-03-10 01:59:59", "America/New_York", "2024-03-10T06:59:59Z"},
		{"gap edge, first after", "2024-03-10 03:00:00", "America/New_York", "2024-03-10T07:00:00Z"},
		{"overlap edge, first after", "2024-10-27 03:00:00", "Europe/Copenhagen", "2024-10-27T02:00:00Z"},
		{"before all changes", "1700-01-01 00:00:00", "UTC", "1700-01-01T00:00:00Z"},
		{"far future", "2124-07-01 12:00:00", "America/New_York", "2124-07-01T16:00:00Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDatetimeInTz(tc.local, "%Y-%m-%d %H:%M:%S", tc.tz)
			require.NoError(t, err)
			assert.Equal(t, tc.wantUTC, time.UnixMilli(got).UTC().Format(time.RFC3339))
		})
	}
	abbrev := []struct{ in, tz, wantUTC string }{
		{"2024-11-03 01:30:00 EDT", "America/New_York", "2024-11-03T05:30:00Z"},
		{"2024-11-03 01:30:00 EST", "America/New_York", "2024-11-03T06:30:00Z"},
		{"2024-10-27 02:30:00 CET", "Europe/Copenhagen", "2024-10-27T01:30:00Z"},
		{"2024-03-10 02:30:00 EST", "America/New_York", "2024-03-10T07:30:00Z"},
	}
	for _, tc := range abbrev {
		got, err := ParseDatetimeInTz(tc.in, "%Y-%m-%d %H:%M:%S %Z", tc.tz)
		require.NoError(t, err, tc.in)
		assert.Equal(t, tc.wantUTC, time.UnixMilli(got).UTC().Format(time.RFC3339), tc.in)
	}
	for _, in := range []string{"2024-07-01 12:00:00 EST", "2024-07-01 12:00:00 CET"} {
		_, err := ParseDatetimeInTz(in, "%Y-%m-%d %H:%M:%S %Z", "America/New_York")
		assert.Error(t, err, in)
	}
}

// TestParseInTimezoneRoundTrip: every instant around every clock change comes back
// from its own wall time, or from the first of the two instants that share it.
func TestParseInTimezoneRoundTrip(t *testing.T) {
	for _, tz := range []string{
		"America/New_York", "America/Sao_Paulo", "Europe/Copenhagen", "Asia/Beirut", "Atlantic/Azores",
		"Australia/Lord_Howe", "Pacific/Apia", "Asia/Kathmandu", "Africa/Casablanca", "America/St_Johns",
	} {
		loc, err := time.LoadLocation(tz)
		require.NoError(t, err)
		for probe := time.Date(1970, 1, 1, 0, 0, 0, 0, loc); probe.Year() < 2030; {
			_, end := probe.ZoneBounds()
			if end.IsZero() {
				break
			}
			for d := -26 * time.Hour; d <= 26*time.Hour; d += 15 * time.Minute {
				at := end.Add(d).In(loc)
				wall := at.Format("2006-01-02 15:04:05")
				got, err := ParseDatetimeInTz(wall, "%Y-%m-%d %H:%M:%S", tz)
				require.NoError(t, err, "%s %s", tz, wall)
				back := time.UnixMilli(got).In(loc)
				require.Equal(t, wall, back.Format("2006-01-02 15:04:05"), tz)
				require.False(t, back.After(at), "%s %s: a later instant with the same wall time", tz, wall)
			}
			probe = end.In(loc)
		}
	}
}

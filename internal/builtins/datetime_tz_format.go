package builtins

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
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

	local := time.Date(year, time.Month(month), day, hour, minute, second, nsec, time.UTC)
	if local.Year() != year || int(local.Month()) != month || local.Day() != day {
		return 0, fmt.Errorf("invalid calendar date: %04d-%02d-%02d", year, month, day)
	}
	t := local
	switch {
	case hasOffset:
		t = local.Add(-time.Duration(offsetSec) * time.Second)
	case hasZoneToken && (zoneToken == "UTC" || zoneToken == "GMT" || zoneToken == "Z"):
		// t = local
	default:
		instant, err := resolveLocalTime(local, defaultLoc, zoneToken)
		if err != nil {
			return 0, err
		}
		t = instant
	}
	if hasWeekday && local.Weekday() != wantWeekday {
		return 0, fmt.Errorf("weekday mismatch: %04d-%02d-%02d is %s, not %s",
			year, month, day, dtWeekdaysFull[local.Weekday()], dtWeekdaysFull[wantWeekday])
	}
	return t.UnixMilli(), nil
}

// resolveLocalTime finds the instant at which clocks in loc read the given wall
// time (carried in a UTC time.Time). A clock change makes some wall times happen
// twice or never; the rule is the one RFC 5545 section 3.3.5 states, the same for
// every zone:
//
//   - repeated (clocks went back): the first occurrence;
//   - skipped (clocks went forward): read with the UTC offset in force before the
//     change, so the result lies after it by as much as the wall time lay in the gap.
//
// time.Date is not usable here: it documents no choice, and in practice moves a
// skipped time forward east of Greenwich and backward west of it.
//
// abbrev, when not empty, is the zone abbreviation written in the input. It must
// name the zone on either side of the change; for a repeated time it selects the
// reading (01:30 EST, not 01:30 EDT).
func resolveLocalTime(local time.Time, loc *time.Location, abbrev string) (time.Time, error) {
	// UTC offsets lie within +-16 h, so the instant does too. Date-line changes
	// skip a whole day, hence the wider scan for the period before a gap.
	const maxOffset = 16 * time.Hour
	type reading struct {
		at   time.Time
		zone string
	}
	var exact, afterGap []reading
	limit := local.Add(maxOffset)
	for probe := local.Add(-maxOffset - 24*time.Hour).In(loc); ; {
		start, end := probe.ZoneBounds()
		zone, offset := probe.Zone()
		at := local.Add(-time.Duration(offset) * time.Second)
		if (start.IsZero() || !at.Before(start)) && (end.IsZero() || at.Before(end)) {
			exact = append(exact, reading{at, zone})
		}
		if end.IsZero() || end.After(limit) {
			break
		}
		next := end.In(loc)
		nextZone, nextOffset := next.Zone()
		if !at.Before(end) && local.Add(-time.Duration(nextOffset)*time.Second).Before(end) {
			afterGap = append(afterGap, reading{at, zone}, reading{at, nextZone})
		}
		probe = next
	}
	readings := exact
	if len(readings) == 0 {
		readings = afterGap
	}
	if len(readings) == 0 {
		return time.Time{}, fmt.Errorf("no instant found for local time %s in %s", local.Format("2006-01-02 15:04:05"), loc)
	}
	if abbrev == "" {
		return readings[0].at, nil
	}
	for _, r := range readings {
		if r.zone == abbrev {
			return r.at, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported or mismatched timezone abbreviation %q (expected %q)", abbrev, readings[0].zone)
}

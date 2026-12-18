package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// normalizeArgsForFlags moves flags to the front of args so Go's flag package
// can parse them. Go stops parsing at the first non-flag argument, but users
// naturally write `send inbox message --title foo` rather than
// `send --title foo inbox message`.
//
// The flag set is read from fs itself rather than a hand-maintained list of
// names so it never drifts from the FlagSet, and boolean vs value flags are
// distinguished via IsBoolFlag().
//
// Rules:
//  1. Whether the next token is a flag's value is decided by the FLAG, not by
//     the token's first character. A value flag always takes the next token
//     (allowing dash-leading values like `--title "--help is inconsistent"`);
//     a boolean flag never does.
//  2. A known value flag with nothing left to consume is an error.
//  3. Unknown "-x"/"--foo" flags are preserved in flag position rather than
//     appended to positional args (GitHub #1276), so fs.Parse fails loudly
//     instead of silently turning `--body-file foo.txt` into the message body.
//  4. "--" terminates flag scanning and is preserved before positional args so
//     callers can pass dash-leading positional values explicitly.
func normalizeArgsForFlags(args []string, fs *flag.FlagSet) ([]string, error) {
	if fs == nil {
		return args, nil
	}

	// takesValue[name] reports whether that flag consumes the following token.
	// Booleans are identified the way the flag package itself does it.
	takesValue := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		isBool := false
		if bv, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bv.IsBoolFlag() {
			isBool = true
		}
		takesValue[f.Name] = !isBool
	})

	// flagNameOf returns the bare flag name for "-x"/"--x", and whether it is one
	// this set knows.
	flagNameOf := func(arg string) (string, bool) {
		if !strings.HasPrefix(arg, "-") {
			return "", false
		}
		name := strings.TrimLeft(arg, "-")
		if name == "" {
			return "", false
		}
		_, known := takesValue[name]
		return name, known
	}

	var flags, positional []string
	seenTerminator := false

	for i := 0; i < len(args); i++ {
		arg := args[i]

		// "--" ends flag parsing; everything after it is strictly positional.
		if arg == "--" {
			seenTerminator = true
			positional = append(positional, args[i+1:]...)
			break
		}

		// "--name=value" carries its own value; nothing to consume.
		if eq := strings.IndexByte(arg, '='); eq > 0 {
			if _, known := flagNameOf(arg[:eq]); known {
				flags = append(flags, arg)
				continue
			}
			// Unknown "--foo=bar" stays in flag position so fs.Parse rejects it.
			if strings.HasPrefix(arg, "-") && arg[:eq] != "-" {
				flags = append(flags, arg)
				continue
			}
		}

		name, known := flagNameOf(arg)
		if !known {
			// Preserve unknown flag-like tokens in flag position so fs.Parse
			// fails loudly (and -h/--help works). Lone "-" stays positional.
			if strings.HasPrefix(arg, "-") && arg != "-" {
				flags = append(flags, arg)
				continue
			}
			positional = append(positional, arg)
			continue
		}

		flags = append(flags, arg)
		if !takesValue[name] {
			continue // boolean: must not eat the next token
		}
		if i+1 >= len(args) {
			return nil, fmt.Errorf("flag --%s needs a value", name)
		}
		i++
		flags = append(flags, args[i])
	}

	if seenTerminator {
		flags = append(flags, "--")
	}
	return append(flags, positional...), nil
}

// parseNormalizedFlags reorders args so flags after positional arguments are
// recognized by Go's flag package, then calls fs.Parse.
//
// Flag names and boolean-vs-value arity are discovered dynamically from fs via
// normalizeArgsForFlags (fs.VisitAll + IsBoolFlag), so there is no separate
// flag list to drift. The "--" separator terminates flag scanning.
//
// If normalization detects an error (such as a trailing value flag missing its
// argument), parseNormalizedFlags honors fs.ErrorHandling() just like
// flag.FlagSet.Parse: ContinueOnError returns the error, ExitOnError exits 2,
// and PanicOnError panics.
func parseNormalizedFlags(fs *flag.FlagSet, args []string) error {
	if fs == nil {
		return nil
	}
	normalized, err := normalizeArgsForFlags(args, fs)
	if err != nil {
		fmt.Fprintln(fs.Output(), err)
		if fs.Usage != nil {
			fs.Usage()
		} else {
			fs.PrintDefaults()
		}
		switch fs.ErrorHandling() {
		case flag.ContinueOnError:
			return err
		case flag.ExitOnError:
			os.Exit(2)
		case flag.PanicOnError:
			panic(err)
		}
		return err
	}
	return fs.Parse(normalized)
}

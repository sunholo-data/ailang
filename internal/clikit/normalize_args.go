package clikit

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// NormalizeArgsForFlags moves flags to the front of args so Go's flag package
// can parse them even when interleaved after positional arguments.
func NormalizeArgsForFlags(args []string, fs *flag.FlagSet) ([]string, error) {
	if fs == nil {
		return args, nil
	}

	takesValue := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		isBool := false
		if bv, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bv.IsBoolFlag() {
			isBool = true
		}
		takesValue[f.Name] = !isBool
	})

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

		if arg == "--" {
			seenTerminator = true
			positional = append(positional, args[i+1:]...)
			break
		}

		if eq := strings.IndexByte(arg, '='); eq > 0 {
			if _, known := flagNameOf(arg[:eq]); known {
				flags = append(flags, arg)
				continue
			}
			if strings.HasPrefix(arg, "-") && arg[:eq] != "-" {
				flags = append(flags, arg)
				continue
			}
		}

		name, known := flagNameOf(arg)
		if !known {
			if strings.HasPrefix(arg, "-") && arg != "-" {
				flags = append(flags, arg)
				continue
			}
			positional = append(positional, arg)
			continue
		}

		flags = append(flags, arg)
		if !takesValue[name] {
			continue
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

// ParseNormalizedFlags reorders args so flags after positional arguments are
// recognized by Go's flag package, then calls fs.Parse.
func ParseNormalizedFlags(fs *flag.FlagSet, args []string) error {
	if fs == nil {
		return nil
	}
	normalized, err := NormalizeArgsForFlags(args, fs)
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

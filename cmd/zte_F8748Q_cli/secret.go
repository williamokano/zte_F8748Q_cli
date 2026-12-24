package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

// promptMarker is what pflag passes when a secret flag has no value.
const promptMarker = "\x00"

// secretFlag is a flag whose value may be left out to ask for it.
type secretFlag struct {
	value    string
	set, ask bool
}

func (s *secretFlag) String() string { return "" } // never shown as a default
func (s *secretFlag) Type() string   { return "string" }
func (s *secretFlag) Set(value string) error {
	*s = secretFlag{set: true, ask: value == promptMarker}
	if !s.ask {
		s.value = value
	}
	return nil
}

func addSecretFlag(flags *pflag.FlagSet, s *secretFlag, name, short, usage string) {
	flags.VarP(s, name, short, usage)
	flags.Lookup(name).NoOptDefVal = promptMarker
}

// hidePromptMarker keeps the marker out of help texts.
func hidePromptMarker(cmd *cobra.Command) {
	clean := func(f *pflag.Flag) {
		if f.NoOptDefVal == promptMarker {
			f.NoOptDefVal = ""
		}
	}
	cmd.Flags().VisitAll(clean)
	cmd.InheritedFlags().VisitAll(clean)
}

// expandShortPassword turns -pVALUE into --password=VALUE. pflag would read
// VALUE as more short flags, because -p may also be used without a value.
func expandShortPassword(args []string) []string {
	takesValue := map[string]bool{"-u": true, "--username": true, "--host": true, "--config": true, "--ssid": true, "--log-level": true}
	out := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			return append(out, args[i:]...)
		}
		value, short := strings.CutPrefix(arg, "-p")
		if short && value != "" && value[0] != '=' && (i == 0 || !takesValue[args[i-1]]) {
			arg = "--password=" + value
		}
		out = append(out, arg)
	}
	return out
}

func readSecret(in io.Reader) (string, error) {
	data, err := io.ReadAll(in)
	return strings.TrimRight(string(data), "\r\n"), err
}

var errNoTerminal = errors.New("cannot ask for a password without a terminal")

// promptHidden asks on the terminal without showing what is typed.
func promptHidden(ctx context.Context, label string) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", errNoTerminal
	}
	fmt.Fprint(os.Stderr, label+": ")
	defer fmt.Fprintln(os.Stderr)
	type result struct {
		text []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		text, err := term.ReadPassword(fd)
		done <- result{text, err}
	}()
	select {
	case r := <-done:
		return string(r.text), r.err
	case <-ctx.Done():
		// ReadPassword is still waiting, so turn echo back on for it.
		return "", errors.Join(errors.New("cancelled"), term.Restore(fd, state))
	}
}

// Package cli is the `linker` command line. Commands are `noun verb` with
// long flags; output is JSON when stdout is not a terminal (or with
// --json); errors are structured with a code, a suggestion and retryable;
// exit codes differ per error type; state-changing commands take --dry-run.
// `linker schema` prints every command from the same table that drives
// parsing and help.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/client"
)

// Exit codes.
const (
	ExitOK          = 0
	ExitInternal    = 1
	ExitUsage       = 2
	ExitNotFound    = 3
	ExitAuth        = 4
	ExitInvalid     = 5
	ExitUnavailable = 6
	ExitUnsupported = 7
	ExitDryRun      = 10
)

var exitForCode = map[string]int{
	api.CodeBadRequest:   ExitUsage,
	api.CodeNotFound:     ExitNotFound,
	api.CodeUnauthorized: ExitAuth,
	api.CodeInvalid:      ExitInvalid,
	api.CodeConflict:     ExitInvalid,
	api.CodeUnavailable:  ExitUnavailable,
	api.CodeUnsupported:  ExitUnsupported,
	api.CodeInternal:     ExitInternal,
}

// FlagKind is the type of a flag value.
type FlagKind string

// Flag kinds.
const (
	KindString  FlagKind = "string"
	KindBool    FlagKind = "bool"
	KindInt     FlagKind = "int"
	KindStrings FlagKind = "strings" // repeatable
)

// FlagSpec describes one flag.
type FlagSpec struct {
	Name     string   `json:"name"`
	Kind     FlagKind `json:"type"`
	Usage    string   `json:"usage"`
	Required bool     `json:"required,omitempty"`
	Default  string   `json:"default,omitempty"`
	// Enum lists the only values the flag takes (each value, for a
	// repeatable flag). The CLI refuses others before calling the daemon.
	Enum []string `json:"enum,omitempty"`
}

// Command is one `noun verb` command.
type Command struct {
	Noun    string     `json:"noun"`
	Verb    string     `json:"verb"`
	Summary string     `json:"summary"`
	Flags   []FlagSpec `json:"flags,omitempty"`
	// DryRun marks state-changing commands that accept --dry-run.
	DryRun  bool     `json:"dry_run,omitempty"`
	Example string   `json:"example,omitempty"`
	Run     runFunc  `json:"-"`
	Human   humanFn  `json:"-"`
	Local   bool     `json:"-"` // does not need the daemon
	Aliases []string `json:"-"`
}

type runFunc func(ctx context.Context, e *Env) (any, error)
type humanFn func(w io.Writer, v any)

// Env is passed to a running command.
type Env struct {
	Home   string
	Stdin  io.Reader
	Stdout io.Writer
	vals   map[string]any
	set    map[string]bool // flags given on the command line
	client *client.Client
}

// Has reports whether the flag was given (even as an empty value).
func (e *Env) Has(name string) bool { return e.set[name] }

// Str returns a string flag.
func (e *Env) Str(name string) string { return *(e.vals[name].(*string)) }

// Bool returns a bool flag.
func (e *Env) Bool(name string) bool { return *(e.vals[name].(*bool)) }

// Int returns an int flag.
func (e *Env) Int(name string) int { return *(e.vals[name].(*int)) }

// Strs returns a repeatable string flag.
func (e *Env) Strs(name string) []string { return *(e.vals[name].(*multi)) }

// Client returns the daemon client.
func (e *Env) Client() (*client.Client, error) {
	if e.client != nil {
		return e.client, nil
	}
	c, err := client.New(e.Home)
	if err != nil {
		return nil, err
	}
	e.client = c
	return c, nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func (c *Command) name() string {
	if c.Verb == "" {
		return c.Noun
	}
	return c.Noun + " " + c.Verb
}

// Main runs the CLI and returns the exit code.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet("linker", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	home := global.String("home", "", "data directory (default: LINKER_HOME or the user config dir)")
	asJSON := global.Bool("json", false, "force JSON output")
	help := global.Bool("help", false, "show help")
	global.BoolVar(help, "h", false, "show help")
	if err := global.Parse(args); err != nil {
		jsonOut := !isTerminal(stdout) || slices.Contains(args, "--json") || slices.Contains(args, "-json")
		return fail(stderr, jsonOut, &api.Error{Code: api.CodeBadRequest, Message: err.Error(),
			Suggestion: "global flags are --home, --json and --help, before the command; run `linker --help`"})
	}
	rest := global.Args()
	jsonOut := *asJSON || !isTerminal(stdout)
	if *help || len(rest) == 0 {
		printHelp(stdout, nil)
		return ExitOK
	}
	cmd, flagArgs := find(rest)
	if cmd == nil {
		return fail(stderr, jsonOut, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("unknown command %q", strings.Join(rest, " ")),
			Suggestion: "run `linker --help` or `linker schema`"})
	}
	fs := flag.NewFlagSet(cmd.name(), flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	env := &Env{Stdin: stdin, Stdout: stdout, vals: map[string]any{}}
	for _, f := range cmd.Flags {
		switch f.Kind {
		case KindString:
			env.vals[f.Name] = fs.String(f.Name, f.Default, f.Usage)
		case KindBool:
			env.vals[f.Name] = fs.Bool(f.Name, f.Default == "true", f.Usage)
		case KindInt:
			v := 0
			fmt.Sscan(f.Default, &v)
			env.vals[f.Name] = fs.Int(f.Name, v, f.Usage)
		case KindStrings:
			m := &multi{}
			fs.Var(m, f.Name, f.Usage)
			env.vals[f.Name] = m
		}
	}
	if cmd.DryRun {
		env.vals["dry-run"] = fs.Bool("dry-run", false, "validate and show the change without applying it")
	}
	cmdHelp := fs.Bool("help", false, "show help")
	fs.BoolVar(cmdHelp, "h", false, "show help")
	if err := fs.Parse(flagArgs); err != nil {
		return fail(stderr, jsonOut, &api.Error{Code: api.CodeBadRequest, Message: err.Error(), Suggestion: "run `linker " + cmd.name() + " --help`"})
	}
	env.set = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { env.set[f.Name] = true })
	if *cmdHelp {
		printHelp(stdout, cmd)
		return ExitOK
	}
	if fs.NArg() > 0 {
		return fail(stderr, jsonOut, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("unexpected argument %q", fs.Arg(0)),
			Suggestion: "values go in long flags; run `linker " + cmd.name() + " --help`"})
	}
	for _, f := range cmd.Flags {
		if !f.Required {
			continue
		}
		missing := false
		switch f.Kind {
		case KindString:
			missing = env.Str(f.Name) == ""
		case KindStrings:
			missing = len(env.Strs(f.Name)) == 0
		}
		if missing {
			return fail(stderr, jsonOut, &api.Error{Code: api.CodeBadRequest, Message: "--" + f.Name + " is required",
				Suggestion: "run `linker " + cmd.name() + " --help`"})
		}
	}
	if err := checkEnums(cmd, env); err != nil {
		return fail(stderr, jsonOut, err)
	}
	if *home != "" {
		env.Home = *home
	} else {
		h, err := defaultHome()
		// The Linker Helper runs as a system service, where launchd sets no
		// $HOME; its commands do not use Linker's data folder.
		if err != nil && cmd.Noun != "helper" {
			return fail(stderr, jsonOut, err)
		}
		env.Home = h
	}
	ctx, cancel := signalContext()
	defer cancel()
	out, err := cmd.Run(ctx, env)
	if err != nil {
		return fail(stderr, jsonOut, err)
	}
	if out != nil {
		if jsonOut || cmd.Human == nil {
			writeJSON(stdout, out)
		} else {
			cmd.Human(stdout, out)
		}
	}
	if cmd.DryRun && env.Bool("dry-run") {
		return ExitDryRun
	}
	return ExitOK
}

func find(args []string) (*Command, []string) {
	if len(args) >= 2 {
		for _, c := range commands {
			if c.Noun == args[0] && c.Verb == args[1] {
				return c, args[2:]
			}
			for _, a := range c.Aliases {
				if a == args[0]+" "+args[1] {
					return c, args[2:]
				}
			}
		}
	}
	for _, c := range commands {
		if c.Verb == "" && c.Noun == args[0] {
			return c, args[1:]
		}
	}
	return nil, nil
}

func fail(stderr io.Writer, jsonOut bool, err error) int {
	var ae *api.Error
	if !errors.As(err, &ae) {
		ae = &api.Error{Code: api.CodeInternal, Message: err.Error()}
	}
	if jsonOut {
		b, _ := json.Marshal(ae)
		fmt.Fprintln(stderr, string(b))
	} else {
		fmt.Fprintf(stderr, "error: %s\n", ae.Message)
		for _, d := range ae.Details {
			fmt.Fprintf(stderr, "  - %s\n", d)
		}
		if ae.Suggestion != "" {
			fmt.Fprintf(stderr, "hint: %s\n", ae.Suggestion)
		}
	}
	if code, ok := exitForCode[ae.Code]; ok {
		return code
	}
	return ExitInternal
}

func writeJSON(w io.Writer, v any) {
	if raw, ok := v.(json.RawMessage); ok {
		var buf any
		if json.Unmarshal(raw, &buf) == nil {
			v = buf
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// checkEnums refuses a value outside a flag's Enum as a usage error that
// names the allowed values, before anything reaches the daemon.
func checkEnums(cmd *Command, env *Env) error {
	for _, f := range cmd.Flags {
		if len(f.Enum) == 0 || !env.set[f.Name] {
			continue
		}
		var vals []string
		switch f.Kind {
		case KindString:
			vals = []string{env.Str(f.Name)}
		case KindStrings:
			for _, v := range env.Strs(f.Name) {
				vals = append(vals, strings.Split(v, ",")...)
			}
		}
		for _, v := range vals {
			if v = strings.TrimSpace(v); v != "" && !slices.Contains(f.Enum, v) {
				return &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("--%s %q: want %s", f.Name, v, strings.Join(f.Enum, ", ")),
					Suggestion: fmt.Sprintf("--%s takes %s", f.Name, strings.Join(f.Enum, "|"))}
			}
		}
	}
	return nil
}

func printHelp(w io.Writer, c *Command) {
	if c != nil {
		fmt.Fprintf(w, "linker %s — %s\n\nFlags:\n", c.name(), c.Summary)
		for _, f := range c.Flags {
			req := ""
			if f.Required {
				req = " (required)"
			}
			kind := string(f.Kind)
			if len(f.Enum) > 0 {
				kind = strings.Join(f.Enum, "|")
			}
			if f.Kind == KindStrings {
				kind += ", repeatable"
				if len(f.Enum) == 0 {
					kind = "string, repeatable"
				}
			}
			fmt.Fprintf(w, "  --%s <%s>%s\n      %s\n", f.Name, kind, req, f.Usage)
		}
		if c.DryRun {
			fmt.Fprintf(w, "  --dry-run\n      validate and show the change without applying it (exit 10)\n")
		}
		if c.Example != "" {
			fmt.Fprintf(w, "\nExample:\n  %s\n", c.Example)
		}
		return
	}
	fmt.Fprintln(w, "linker — an agent-friendly proxy client (sing-box core)")
	fmt.Fprintln(w, "\nUsage: linker [--home DIR] [--json] <noun> <verb> [--flags]")
	fmt.Fprintln(w, "\nCommands:")
	sorted := append([]*Command(nil), commands...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Noun < sorted[j].Noun })
	for _, c := range sorted {
		fmt.Fprintf(w, "  %-24s %s\n", c.name(), c.Summary)
	}
	fmt.Fprintln(w, "\nOutput is JSON when stdout is not a terminal. Exit codes: 0 ok, 1 internal, 2 usage,")
	fmt.Fprintln(w, "3 not found, 4 auth, 5 invalid/conflict, 6 daemon/core unavailable, 7 unsupported, 10 dry-run ok.")
	fmt.Fprintln(w, "`linker schema` describes every command as JSON.")
}

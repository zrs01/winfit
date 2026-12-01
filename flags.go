package main

import (
	"fmt"

	"github.com/zrs01/winfit/internal/place"

	"github.com/urfave/cli/v3"
)

// moveFlags are the root command's position/size and selector flags.
func moveFlags() []cli.Flag {
	pos := func(name, alias, usage string) cli.Flag {
		return &cli.StringFlag{Name: name, Aliases: []string{alias}, Usage: usage}
	}
	flags := []cli.Flag{
		pos("top", "t", "position from top edge: px or % of work-area height (0 = flush)"),
		pos("bottom", "b", "position from bottom edge: px or % (0 = flush)"),
		pos("left", "l", "position from left edge: px or % of work-area width (0 = flush)"),
		pos("right", "r", "position from right edge: px or % (0 = flush)"),
		&cli.StringFlag{Name: "width", Aliases: []string{"w"}, Usage: "window width: px or % of work area"},
		&cli.StringFlag{Name: "height", Aliases: []string{"H"}, Usage: "window height: px or % (capital -H; -h is help)"},
		&cli.BoolFlag{Name: "keep-aspect", Aliases: []string{"k"}, Usage: "preserve current aspect ratio on resize"},
	}
	flags = append(flags, selectorFlags()...)
	return append(flags, &cli.StringFlag{Name: "monitor", Usage: "reference monitor: 1-based index or display name"})
}

// selectorFlags are the target-selection flags, shared by every subcommand
// that resolves a window (root move, get).
func selectorFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "hwnd", Usage: "target this exact window handle (hex, from 'winfit list')"},
		&cli.StringFlag{Name: "title", Usage: "target window whose title contains this"},
		&cli.StringFlag{Name: "app", Usage: "target window whose executable name contains this"},
		&cli.BoolFlag{Name: "topmost", Usage: "among several matches, pick the frontmost"},
	}
}

// getFlags are `winfit get`'s flags: the selectors plus machine-readable
// output. No geometry flags — get never moves anything.
func getFlags() []cli.Flag {
	return append(selectorFlags(),
		&cli.BoolFlag{Name: "json", Usage: "emit one JSON object on stdout"},
	)
}

// specFromFlags parses the position/size flags into a place.Spec.
func specFromFlags(c *cli.Command) (place.Spec, error) {
	var s place.Spec
	pairs := []struct {
		flag string
		size bool
		dst  **place.Value
	}{
		{"top", false, &s.Top},
		{"bottom", false, &s.Bottom},
		{"left", false, &s.Left},
		{"right", false, &s.Right},
		{"width", true, &s.Width},
		{"height", true, &s.Height},
	}
	for _, p := range pairs {
		if raw := c.String(p.flag); raw != "" {
			v, err := place.ParseValue(raw, p.size)
			if err != nil {
				return s, fmt.Errorf("--%s: %w", p.flag, err)
			}
			*p.dst = &v
		}
	}
	s.KeepAspect = c.Bool("keep-aspect")
	return s, nil
}

// listFlags narrow `winfit list` output; same semantics as the root
// selectors.
func listFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "title", Usage: "only windows whose title contains this"},
		&cli.StringFlag{Name: "app", Usage: "only windows whose executable name contains this"},
	}
}

// splitPositional splits the root command's raw positional args into the
// implicit --app target and the edge values (top/right/bottom/left), in
// slot order. A first token that parses as a position value means no
// target was given — the self-console form — so every token is a value.
func splitPositional(args []string) (app string, values []string) {
	if len(args) == 0 {
		return "", nil
	}
	if _, err := place.ParseValue(args[0], false); err == nil {
		return "", args
	}
	return args[0], args[1:]
}

// shorthandConflicts returns the names of the root command's flags that
// must not be combined with the positional shorthand. Kept explicit rather
// than enumerated so a newly added flag is reviewed here, not silently
// accepted. Anything not listed as forbidden (--monitor, --topmost,
// --keep-aspect) is allowed.
func shorthandConflicts(c *cli.Command) []string {
	var bad []string
	for _, name := range []string{"top", "right", "bottom", "left", "width", "height", "app", "title", "hwnd"} {
		if c.IsSet(name) {
			bad = append(bad, "--"+name)
		}
	}
	return bad
}

// mergePositional fills the spec's position slots from positional values,
// in slot order (top/right/bottom/left). Fewer than four values leaves the
// trailing slots nil. A bad value yields a runtime-style error (exit 1),
// mirroring specFromFlags.
func mergePositional(s *place.Spec, values []string) error {
	slots := []struct {
		p **place.Value
		n string
	}{
		{&s.Top, "top"},
		{&s.Right, "right"},
		{&s.Bottom, "bottom"},
		{&s.Left, "left"},
	}
	if len(values) > len(slots) {
		return cli.Exit(fmt.Sprintf("winfit: too many arguments: got %d, expected at most: app [top [right [bottom [left]]]]", len(values)), 2)
	}
	for i, raw := range values {
		v, err := place.ParseValue(raw, false)
		if err != nil {
			return fmt.Errorf("%s: %w", slots[i].n, err)
		}
		*slots[i].p = &v
	}
	return nil
}

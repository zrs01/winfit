package main

import (
	"context"
	"errors"
	"testing"

	"github.com/urfave/cli/v3"
	"github.com/zrs01/winfit/internal/place"
)

// The split decides whether the first token is an implicit --app target
// (anything that does NOT parse as a value) or a leading position value
// (the self-console form).
func TestSplitPositional(t *testing.T) {
	tests := []struct {
		name string
		args []string
		app  string
		vals []string
	}{
		{"bare", []string{}, "", nil},
		{"target only", []string{"notepad"}, "notepad", nil},
		{"target + values", []string{"notepad", "0", "60%", "0", "0"}, "notepad", []string{"0", "60%", "0", "0"}},
		{"target + trailing values", []string{"notepad", "0", "60%"}, "notepad", []string{"0", "60%"}},
		{"value-only self form", []string{"0", "60%", "0", "0"}, "", []string{"0", "60%", "0", "0"}},
		{"negative value target-less", []string{"-50", "10%"}, "", []string{"-50", "10%"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, vals := splitPositional(tt.args)
			if app != tt.app {
				t.Errorf("app = %q, want %q", app, tt.app)
			}
			if !equalStrings(vals, tt.vals) {
				t.Errorf("vals = %v, want %v", vals, tt.vals)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// mergePositional fills the spec in top/right/bottom/left slot order;
// missing trailing values leave the slot nil.
func TestMergePositional(t *testing.T) {
	t.Run("fills slots in order", func(t *testing.T) {
		var s place.Spec
		if err := mergePositional(&s, []string{"0", "60%"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if s.Top == nil || s.Top.Pct || s.Top.Num != 0 {
			t.Errorf("Top = %+v, want 0px", s.Top)
		}
		if s.Right == nil || !s.Right.Pct || s.Right.Num != 60 {
			t.Errorf("Right = %+v, want 60%%", s.Right)
		}
		if s.Bottom != nil || s.Left != nil {
			t.Errorf("Bottom/Left = %+v/%+v, want nil", s.Bottom, s.Left)
		}
	})
	t.Run("negative value stays a position (no size validation)", func(t *testing.T) {
		var s place.Spec
		if err := mergePositional(&s, []string{"-50"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if s.Top == nil || s.Top.Pct || s.Top.Num != -50 {
			t.Errorf("Top = %+v, want -50px", s.Top)
		}
	})
	t.Run("bad value names the slot", func(t *testing.T) {
		var s place.Spec
		err := mergePositional(&s, []string{"0", "abc"})
		if err == nil || err.Error() != `right: invalid number "abc"` {
			t.Fatalf("err = %v, want right: invalid number \"abc\"", err)
		}
	})
	t.Run("more than four values is a usage error", func(t *testing.T) {
		var s place.Spec
		err := mergePositional(&s, []string{"0", "0", "0", "0", "0"})
		if err == nil {
			t.Fatal("expected an error")
		}
		var ec cli.ExitCoder
		if !errors.As(err, &ec) {
			t.Fatalf("err = %v, want a cli.ExitCoder", err)
		}
		if ec.ExitCode() != 2 {
			t.Fatalf("exit code = %d, want 2", ec.ExitCode())
		}
	})
}

// The conflict check runs against the real flags attached to the root
// command — the same IsSet behavior runMove relies on.
func TestShorthandConflicts(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"pure shorthand", []string{"winfit", "notepad", "0", "60%"}, nil},
		{"shorthand + position flag", []string{"winfit", "notepad", "0", "--top", "1"}, []string{"--top"}},
		{"shorthand + size flag", []string{"winfit", "notepad", "0", "--width=100"}, []string{"--width"}},
		{"shorthand + selector", []string{"winfit", "notepad", "0", "--title", "x"}, []string{"--title"}},
		{"shorthand + app flag", []string{"winfit", "notepad", "0", "--app", "notepad"}, []string{"--app"}},
		{"shorthand + monitor is allowed", []string{"winfit", "notepad", "0", "--monitor", "1"}, nil},
		{"shorthand + topmost is allowed", []string{"winfit", "notepad", "0", "--topmost"}, nil},
		{"shorthand + keep-aspect is allowed", []string{"winfit", "notepad", "0", "-k"}, nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			cmd := &cli.Command{
				Name:  "winfit",
				Flags: moveFlags(),
				Action: func(_ context.Context, c *cli.Command) error {
					got = shorthandConflicts(c)
					return nil
				},
			}
			if err := cmd.Run(context.Background(), tt.args); err != nil {
				t.Fatalf("cmd.Run: %v", err)
			}
			if !equalStrings(got, tt.want) {
				t.Fatalf("conflicts = %v, want %v", got, tt.want)
			}
		})
	}
}

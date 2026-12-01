package place

import (
	"testing"
)

func v(s string) *Value {
	val, err := ParseValue(s, false)
	if err != nil {
		panic(err)
	}
	return &val
}

func sv(s string) *Value {
	val, err := ParseValue(s, true)
	if err != nil {
		panic(err)
	}
	return &val
}

func TestParseValue(t *testing.T) {
	for _, tc := range []struct {
		in    string
		size  bool
		want  Value
		isErr bool
	}{
		{in: "100", want: Value{Num: 100}},
		{in: "-50", want: Value{Num: -50}},
		{in: "50%", want: Value{Pct: true, Num: 50}},
		{in: "33.3%", want: Value{Pct: true, Num: 33.3}},
		{in: " 20 % ", want: Value{Num: 0}, isErr: true}, // stray space before %
		{in: "edge", isErr: true},
		{in: "", isErr: true},
		{in: "100", size: true, want: Value{Num: 100}},
		{in: "0", size: true, isErr: true},
		{in: "-10", size: true, isErr: true},
	} {
		got, err := ParseValue(tc.in, tc.size)
		if tc.isErr {
			if err == nil {
				t.Errorf("ParseValue(%q,%v) want error, got %+v", tc.in, tc.size, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseValue(%q,%v) unexpected error %v", tc.in, tc.size, err)
			continue
		}
		if got.Pct != tc.want.Pct || got.Num != tc.want.Num {
			t.Errorf("ParseValue(%q,%v) = %+v, want %+v", tc.in, tc.size, got, tc.want)
		}
	}
}

func TestResolve(t *testing.T) {
	if got := (Value{Pct: true, Num: 25}).Resolve(2560); got != 640 {
		t.Errorf("25%% of 2560 = %d, want 640", got)
	}
	if got := (Value{Num: -50}).Resolve(1000); got != -50 {
		t.Errorf("absolute -50 = %d", got)
	}
}

var (
	wa1920 = Rect{X: 0, Y: 0, W: 1920, H: 1040} // work area, taskbar excluded
	cur100 = Rect{X: 300, Y: 200, W: 800, H: 600}
)

func TestComputePositions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		spec    Spec
		want    Rect
		resized bool
	}{
		{
			name: "left+top absolute px",
			spec: Spec{Left: v("100"), Top: v("50")},
			want: Rect{X: 100, Y: 50, W: 800, H: 600},
		},
		{
			name: "right anchor keeps size",
			spec: Spec{Right: v("0")},
			want: Rect{X: 1920 - 800, Y: 200, W: 800, H: 600},
		},
		{
			name: "percent position",
			spec: Spec{Left: v("25%"), Top: v("10%")},
			want: Rect{X: 480, Y: 104, W: 800, H: 600},
		},
		{
			name: "derived size from left+right",
			spec: Spec{Left: v("20"), Right: v("20")},
			want: Rect{X: 20, Y: 200, W: 1880, H: 600}, resized: true,
		},
		{
			name: "mixed px and pct derived size",
			spec: Spec{Left: v("100"), Right: v("20%")},
			want: Rect{X: 100, Y: 200, W: 1920 - 100 - 384, H: 600}, resized: true,
		},
		{
			name: "explicit width wins over left+right derivation",
			spec: Spec{Left: v("10"), Right: v("10"), Width: sv("500")},
			want: Rect{X: 10, Y: 200, W: 500, H: 600}, resized: true,
		},
		{
			name: "no horizontal flags keeps x",
			spec: Spec{Top: v("0")},
			want: Rect{X: 300, Y: 0, W: 800, H: 600},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Compute(wa1920, cur100, tc.spec, 100, 100, Insets{})
			if got.Rect != tc.want || got.Resized != tc.resized {
				t.Fatalf("got %+v resized=%v, want %+v resized=%v (warnings: %v)",
					got.Rect, got.Resized, tc.want, tc.resized, got.Warnings)
			}
		})
	}
}

func TestComputeSizes(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec Spec
		want Rect
	}{
		{
			name: "width 50pct anchored left",
			spec: Spec{Width: sv("50%"), Left: v("0")},
			want: Rect{X: 0, Y: 200, W: 960, H: 600},
		},
		{
			name: "explicit edges + 100pct fills work area",
			spec: Spec{Width: sv("100%"), Height: sv("100%"), Left: v("0"), Top: v("0")},
			want: Rect{X: 0, Y: 0, W: 1920, H: 1040},
		},
		{
			name: "100pct without edges keeps current corner (hangs off)",
			spec: Spec{Width: sv("100%"), Height: sv("100%")},
			want: Rect{X: 300, Y: 200, W: 1920, H: 1040},
		},
		{
			name: "size beyond work area kept",
			spec: Spec{Width: sv("300%"), Height: sv("4000")},
			want: Rect{X: 300, Y: 200, W: 5760, H: 4000},
		},
		{
			name: "position beyond work area kept on resize",
			spec: Spec{Width: sv("800"), Height: sv("600"), Left: v("1500")},
			want: Rect{X: 1500, Y: 200, W: 800, H: 600},
		},
		{
			name: "bottom-right anchor holds edge on resize",
			spec: Spec{Width: sv("800")},
			want: Rect{X: 300, Y: 200, W: 800, H: 600}, // unchanged: cur not flush
		},
		{
			name: "size below system minimum clamped up",
			spec: Spec{Width: sv("1")},
			want: Rect{X: 300, Y: 200, W: 100, H: 600},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Compute(wa1920, cur100, tc.spec, 100, 100, Insets{})
			if got.Rect != tc.want {
				t.Fatalf("got %+v, want %+v (warnings: %v)", got.Rect, tc.want, got.Warnings)
			}
		})
	}
}

// border7 is the invisible resize border of a thick-frame window at 100%
// scaling: drawn on left/right/bottom only, so the top needs no compensation.
var border7 = Insets{Left: 7, Top: 0, Right: 7, Bottom: 7}

func TestInsetsVisibleFrameRoundTrip(t *testing.T) {
	frame := Rect{X: 100, Y: 50, W: 800, H: 600}
	vis := border7.Visible(frame)
	// Top inset is 0, so only the bottom border comes off the height.
	if vis != (Rect{X: 107, Y: 50, W: 786, H: 593}) {
		t.Fatalf("Visible = %+v", vis)
	}
	if back := border7.Frame(vis); back != frame {
		t.Fatalf("Frame(Visible(r)) = %+v, want %+v", back, frame)
	}
	// No measurable border: the two rects coincide.
	var none Insets
	if none.Visible(frame) != frame || none.Frame(frame) != frame {
		t.Fatal("zero insets must not move the rect")
	}
}

// A 0 edge means flush to the eye, like Snap: the visible bounds land on the
// work-area edge and the invisible border hangs outside it.
func TestComputeFlushToEdgeOverhangsBorder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		spec    Spec
		want    Rect // frame rect — what SetWindowPos takes
		resized bool
	}{
		{
			name: "left 0 pushes the frame to -7",
			spec: Spec{Left: v("0")},
			want: Rect{X: -7, Y: 200, W: 800, H: 600},
		},
		{
			name: "top 0 needs no compensation",
			spec: Spec{Top: v("0")},
			want: Rect{X: 300, Y: 0, W: 800, H: 600},
		},
		{
			name: "right 0 hangs 7 px past the right edge",
			spec: Spec{Right: v("0")},
			want: Rect{X: 1920 - 800 + 7, Y: 200, W: 800, H: 600},
		},
		{
			name: "bottom 0 hangs 7 px past the bottom edge",
			spec: Spec{Bottom: v("0")},
			want: Rect{X: 300, Y: 1040 - 600 + 7, W: 800, H: 600},
		},
		{
			name: "derived width is the work area plus both borders",
			spec: Spec{Left: v("0"), Right: v("0")},
			want: Rect{X: -7, Y: 200, W: 1920 + 14, H: 600}, resized: true,
		},
		{
			name: "fill flags cover the work area exactly",
			spec: Spec{Left: v("0"), Top: v("0"), Width: sv("100%"), Height: sv("100%")},
			// Frame = work area + left/right borders, + bottom border only
			// (the top has none).
			want: Rect{X: -7, Y: 0, W: 1934, H: 1047}, resized: true,
		},
		{
			name: "a nonzero offset is measured from the visible edge",
			spec: Spec{Left: v("100"), Top: v("50")},
			want: Rect{X: 93, Y: 50, W: 800, H: 600},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Compute(wa1920, cur100, tc.spec, 100, 100, border7)
			if got.Rect != tc.want || got.Resized != tc.resized {
				t.Fatalf("got %+v resized=%v, want %+v resized=%v (warnings: %v)",
					got.Rect, got.Resized, tc.want, tc.resized, got.Warnings)
			}
			// The flag contract in reverse: measuring what the user sees must
			// read back the offsets that were asked for.
			o := EdgeOffsetsFrom(wa1920, border7.Visible(got.Rect))
			if tc.spec.Left != nil && o.Left != tc.spec.Left.Resolve(wa1920.W) {
				t.Errorf("left offset read back as %d, want %d", o.Left, tc.spec.Left.Resolve(wa1920.W))
			}
			if tc.spec.Right != nil && o.Right != tc.spec.Right.Resolve(wa1920.W) {
				t.Errorf("right offset read back as %d, want %d", o.Right, tc.spec.Right.Resolve(wa1920.W))
			}
			if tc.spec.Top != nil && o.Top != tc.spec.Top.Resolve(wa1920.H) {
				t.Errorf("top offset read back as %d, want %d", o.Top, tc.spec.Top.Resolve(wa1920.H))
			}
			if tc.spec.Bottom != nil && o.Bottom != tc.spec.Bottom.Resolve(wa1920.H) {
				t.Errorf("bottom offset read back as %d, want %d", o.Bottom, tc.spec.Bottom.Resolve(wa1920.H))
			}
		})
	}
}

// The resize anchor fires on visible contact, so a window the OS snapped to
// the work-area edge (frame rect already overhanging) grows leftward instead
// of sliding right.
func TestComputeAnchorHeldWhenVisiblyFlush(t *testing.T) {
	// Drawn right edge exactly on wa.Right(): cur.Right() - border7.Right,
	// i.e. the frame rect already overhangs the work area by the border.
	cur := Rect{X: 1920 + 7 - 800, Y: 440, W: 800, H: 600}
	got := Compute(wa1920, cur, Spec{Width: sv("400")}, 100, 100, border7)
	want := Rect{X: 1920 + 7 - 414, Y: 440, W: 414, H: 600}
	if got.Rect != want {
		t.Fatalf("got %+v, want %+v", got.Rect, want)
	}
}

// The system minimum is a frame-rect constraint: the border counts toward it.
func TestComputeMinimumIsFrameSized(t *testing.T) {
	got := Compute(wa1920, cur100, Spec{Width: sv("1")}, 100, 100, border7)
	if got.Rect.W != 100 {
		t.Fatalf("frame width %d, want the 100 px minimum", got.Rect.W)
	}
	if v := border7.Visible(got.Rect); v.W != 86 {
		t.Fatalf("visible width %d, want 100 minus both borders", v.W)
	}
}

func TestComputeFlushAnchorHeld(t *testing.T) {
	// Window already flush right+bottom: resize grows leftward/upward.
	cur := Rect{X: 1920 - 800, Y: 1040 - 600, W: 800, H: 600}
	got := Compute(wa1920, cur, Spec{Width: sv("400"), Height: sv("300")}, 100, 100, Insets{})
	if got.Rect != (Rect{X: 1920 - 400, Y: 1040 - 300, W: 400, H: 300}) {
		t.Fatalf("got %+v", got.Rect)
	}
}

func TestComputeMoveOnlyOffScreen(t *testing.T) {
	// Move-only applies no reachability floor: the window may be pushed
	// partly or fully past any work-area edge.
	got := Compute(wa1920, cur100, Spec{Left: v("5000"), Top: v("-5000")}, 100, 100, Insets{})
	want := Rect{X: 5000, Y: -5000, W: 800, H: 600}
	if got.Rect != want {
		t.Fatalf("got %+v, want %+v", got.Rect, want)
	}
	if got.Resized {
		t.Fatal("move-only flagged as resized")
	}
}

func TestComputeKeepAspect(t *testing.T) {
	// cur aspect 800/600 = 4:3.
	t.Run("both dims contain fit", func(t *testing.T) {
		got := Compute(wa1920, cur100, Spec{Width: sv("960"), Height: sv("600"), KeepAspect: true}, 100, 100, Insets{})
		// box 960x600 ratio 1.6 > 1.333 ??h stays 600, w = 600*4/3 = 800
		if got.Rect.W != 800 || got.Rect.H != 600 {
			t.Fatalf("got %+v", got.Rect)
		}
	})
	t.Run("single dim scales other", func(t *testing.T) {
		got := Compute(wa1920, cur100, Spec{Width: sv("400"), KeepAspect: true}, 100, 100, Insets{})
		if got.Rect.W != 400 || got.Rect.H != 300 {
			t.Fatalf("got %+v, want 400x300", got.Rect)
		}
	})
	t.Run("derived width and aspect beyond work area kept", func(t *testing.T) {
		got := Compute(wa1920, cur100, Spec{Left: v("0"), Right: v("0"), KeepAspect: true}, 100, 100, Insets{})
		// width 1920 ??h = 1440 (4:3); no proportional shrink to the work area.
		if got.Rect.W != 1920 || got.Rect.H != 1440 {
			t.Fatalf("got %+v, want 1920x1440", got.Rect)
		}
	})
}

func TestComputeMonitorMoveCarriesOffsets(t *testing.T) {
	wa2 := Rect{X: 2560, Y: 0, W: 2560, H: 1400}
	old := Rect{X: 0, Y: 0, W: 1920, H: 1040}
	got := Compute(wa2, cur100, Spec{OriginWA: &old}, 100, 100, Insets{})
	if got.Rect.X != 2560+300 || got.Rect.Y != 200 {
		t.Fatalf("got %+v, want offsets 300/200 carried to x=2860", got.Rect)
	}
	// With an explicit position flag the flag wins over the carried offset.
	got = Compute(wa2, cur100, Spec{Left: v("10"), OriginWA: &old}, 100, 100, Insets{})
	if got.Rect.X != 2570 {
		t.Fatalf("got %+v", got.Rect)
	}
}

// Property-style invariant: whenever a resize is requested, the result
// keeps at least the system-minimum size, whatever the request.
func TestInvariantSizeFloor(t *testing.T) {
	areas := []Rect{
		{X: 0, Y: 0, W: 1920, H: 1040},
		{X: 1920, Y: -100, W: 2560, H: 1400},
		{X: 0, Y: 0, W: 800, H: 600},
	}
	reqs := []Spec{
		{Width: sv("20000"), Height: sv("20000")},
		{Width: sv("150%"), Left: v("-9999"), Top: v("-9999")},
		{Left: v("0"), Right: v("0"), Bottom: v("0")},
		{Width: sv("1"), Height: sv("1"), Right: v("5000"), KeepAspect: true},
	}
	insets := []Insets{{}, border7}
	for _, wa := range areas {
		for _, s := range reqs {
			for _, in := range insets {
				got := Compute(wa, Rect{X: wa.X + 50, Y: wa.Y + 50, W: 500, H: 400}, s, 100, 100, in)
				r := got.Rect
				if !got.Resized {
					continue
				}
				// The floor applies to the frame rect the window manager clamps.
				if r.W < 100 || r.H < 100 {
					t.Errorf("wa %v insets %+v spec %+v: size %dx%d below min", wa, in, s, r.W, r.H)
				}
			}
		}
	}
}

func TestEdgeOffsetsFrom(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 1920, H: 1040}
	for _, tc := range []struct {
		wa, r Rect
		want  EdgeOffsets
	}{
		{wa, Rect{X: 0, Y: 0, W: 800, H: 600}, EdgeOffsets{Left: 0, Top: 0, Right: 1120, Bottom: 440}},
		{wa, Rect{X: 100, Y: 50, W: 800, H: 600}, EdgeOffsets{Left: 100, Top: 50, Right: 1020, Bottom: 390}},
		{Rect{X: 1920, Y: 0, W: 1920, H: 1040}, Rect{X: 1930, Y: 10, W: 100, H: 100}, EdgeOffsets{Left: 10, Top: 10, Right: 1810, Bottom: 930}},
		{wa, Rect{X: 1900, Y: 1000, W: 200, H: 200}, EdgeOffsets{Left: 1900, Top: 1000, Right: -180, Bottom: -160}},
	} {
		if got := EdgeOffsetsFrom(tc.wa, tc.r); got != tc.want {
			t.Errorf("EdgeOffsetsFrom(%v, %v) = %+v want %+v", tc.wa, tc.r, got, tc.want)
		}
	}
}

func TestPercentagesFrom(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 2000, H: 1000}
	got := PercentagesFrom(wa, Rect{X: 100, Y: 200, W: 1000, H: 500})
	want := Percentages{Left: 5, Top: 20, Right: 45, Bottom: 30, Width: 50, Height: 50}
	if got != want {
		t.Errorf("PercentagesFrom = %+v want %+v", got, want)
	}
	// A full-work-area window reads as 100% on both axes and 0 at the edges.
	full := PercentagesFrom(wa, wa)
	if full.Width != 100 || full.Height != 100 || full.Left != 0 || full.Bottom != 0 {
		t.Errorf("a full-work-area window should read 100 size / 0 edges, got %+v", full)
	}
	// Degenerate work area must not divide by zero.
	if z := PercentagesFrom(Rect{}, Rect{W: 10, H: 10}); z != (Percentages{}) {
		t.Errorf("zero extent should be all zeros, got %+v", z)
	}
}

func TestInsetsFromRects(t *testing.T) {
	frame := Rect{X: 0, Y: 0, W: 974, H: 1047}
	for _, tc := range []struct {
		name    string
		visible Rect
		want    Insets
	}{
		{
			name:    "thick frame at 100%: border on left/right/bottom only",
			visible: Rect{X: 7, Y: 0, W: 960, H: 1040},
			want:    Insets{Left: 7, Top: 0, Right: 7, Bottom: 7},
		},
		{
			name:    "no border: the two rects agree",
			visible: frame,
			want:    Insets{},
		},
		{
			name:    "visible bounds outside the frame are not a border",
			visible: Rect{X: -7, Y: 0, W: 960, H: 1040},
			want:    Insets{},
		},
		{
			name:    "a border wider than any metric reaches is stale",
			visible: Rect{X: 100, Y: 0, W: 774, H: 1040},
			want:    Insets{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := InsetsFromRects(frame, tc.visible); got != tc.want {
				t.Errorf("InsetsFromRects(%v, %v) = %+v, want %+v", frame, tc.visible, got, tc.want)
			}
		})
	}
	// Each edge stays inside maxInset, yet together they swallow a tiny
	// window whole: unusable, fall back to the frame rect.
	tiny := Rect{X: 0, Y: 0, W: 100, H: 60}
	if got := InsetsFromRects(tiny, Rect{X: 50, Y: 0, W: 0, H: 60}); got != (Insets{}) {
		t.Errorf("bounds that leave nothing visible should be rejected, got %+v", got)
	}
}

// The values `winfit get` prints must be the ones the flags take, so a
// measured window can be restored at 150% scaling without drift.
func TestPhysicalToLogical(t *testing.T) {
	for _, tc := range []struct {
		px    int
		scale float64
		want  int
	}{
		{150, 1.5, 100},
		{151, 1.5, 101},
		{75, 1.5, 50},
		{100, 1, 100},
		{-150, 1.5, -100},
		{100, 0, 100}, // unknown scale: report as-is
	} {
		if got := PhysicalToLogical(tc.px, tc.scale); got != tc.want {
			t.Errorf("PhysicalToLogical(%d, %v) = %d want %d", tc.px, tc.scale, got, tc.want)
		}
	}
	// Round-trip: a logical request scaled up must read back at the same size.
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		for _, logical := range []int{0, 1, 100, 800, 1920} {
			phys := int(float64(logical) * scale)
			if back := PhysicalToLogical(phys, scale); back != logical {
				t.Errorf("scale %v: %d logical -> %d px -> %d logical", scale, logical, phys, back)
			}
		}
	}
}

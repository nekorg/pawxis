package list

import (
	"testing"

	"go.rockorager.dev/vaxis"
	"go.rockorager.dev/vaxis/vxfw"
)

func TestDynamicSmoothScroll(t *testing.T) {
	d := &Dynamic{}
	half := vaxis.Scroll{DY: 20, Unit: vaxis.ScrollUnitWheel} // 3 lines a click, so half a line
	for i, want := range []int{0, 1, 1, 2} {
		_, _ = d.HandleEvent(half, vxfw.TargetPhase)
		if d.scroll.pending != want {
			t.Fatalf("after %d: pending %d, want %d", i+1, d.scroll.pending, want)
		}
	}
	// turning around drops the half line built up the other way
	_, _ = d.HandleEvent(half, vxfw.TargetPhase)
	up := half
	up.DY = -20
	_, _ = d.HandleEvent(up, vxfw.TargetPhase)
	_, _ = d.HandleEvent(up, vxfw.TargetPhase)
	if d.scroll.pending != 1 {
		t.Fatalf("pending %d, want 1", d.scroll.pending)
	}
}

package terminal

import (
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/vt"
	"github.com/nsgo-dev/nsgo/core"
)

// cursorBlink runs on the platform's animation graph. Only the cursor's
// alpha is bound: the screen stays cached and the engine does no frame work.
// Its phase depends on the blink state alone, never on the cursor's place:
// a TUI moves the cursor as it redraws, and restarting the blink on every
// move kept it lit and flickering between the places it is drawn.
func (v *view) cursorBlink() {
	v.cursorAlpha = core.NewAnimatedValue(v.cx, 1)
	v.cursor = core.NewSignal(v.cx, vt.Cursor{})
	v.blinkOn = core.NewSignal(v.cx, false)
	v.cx.Effect(func() {
		cur := v.cursor.Get()
		on := cur.Visible && cur.InView && cur.Blinking && v.focused.Get() && v.composing.Get() == "" && !v.cx.Env().ReduceMotion()
		if v.blinkOn.Get() != on {
			v.blinkOn.Set(on)
		}
	})
	var run *core.AnimationRun
	v.cx.Cleanup(func() {
		if run != nil {
			run.Stop()
		}
	})
	v.cx.Effect(func() {
		if !v.blinkOn.Get() {
			if run != nil {
				run.Stop()
				run = nil
			}
			v.cursorAlpha.Set(1)
			return
		}
		if run != nil {
			return
		}
		animation := core.ValueKeyframes(v.cursorAlpha, core.KeyframeTiming{Duration: time.Second, Iterations: core.Forever, Easing: core.StepsEasing(1, core.JumpEnd)}, core.StopAt(0, 1), core.StopAt(0.5, 0), core.StopAt(1, 1))
		run = v.cx.StartAnimation(core.AtFrameRate(animation, 2), nil)
	})
}

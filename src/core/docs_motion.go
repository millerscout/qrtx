package qrtx

import (
	"fmt"
	"strings"
)

// Animation of the wiki SVG. It is CSS in a <style> inside the file, so it runs
// when a page shows the SVG through <img> and needs no script and no SMIL
// element. All timings come from the step count by integer arithmetic, so the
// bytes are the same on every run. Nothing is hidden: the drawing without the
// animation is the whole picture, and a reduced-motion rule turns it off.

const (
	motionStepMaxCS   = 120 // a step lasts at most 1.2 s
	motionBudgetCS    = 1000
	motionPauseCS     = 100 // the pause at the end of a loop
	motionSeqMaxSteps = 100 // longer flows play as flowing dashes
	motionDim         = "#cbd5e1"
	motionLit         = "#2dd4bf"
	motionGlow        = "#fde047"
)

// motionTiming returns the step time and loop length, in centiseconds, for a
// flow of n steps. The loop is at most 11 s for any n.
func motionTiming(n int) (step, loop int) {
	step = min(motionStepMaxCS, motionBudgetCS/max(n, 1))
	step = max(step, 1)
	return step, step*n + motionPauseCS
}

func csSeconds(cs int) string { return fmt.Sprintf("%d.%02ds", cs/100, cs%100) }

// pct writes x of loop as a percentage with two decimals.
func pct(x, loop int) string {
	h := x * 10000 / loop
	return fmt.Sprintf("%d.%02d%%", h/100, h%100)
}

// motionStyle returns the <style> element of a flow of n steps in mode. With
// themed set, each animated colour is its literal followed by the same property
// read from a theme custom property with the literal as fallback, so one set of
// keyframes serves both colour schemes; the sequence renderer passes false and
// keeps its literal colours.
func motionStyle(mode string, n int, themed bool) string {
	col := func(prop, literal, name string) string {
		if !themed {
			return prop + ":" + literal
		}
		return prop + ":" + literal + ";" + prop + ":" + themeVar(name)
	}
	var b strings.Builder
	b.WriteString("<style>\n")
	switch mode {
	case MotionFlow:
		fmt.Fprintf(&b, ".base{animation:dash 1.20s linear infinite}\n")
		lit := col("stroke", motionLit, "lit") + ";"
		fmt.Fprintf(&b, "@keyframes dash{from{%sstroke-dasharray:8 6;stroke-dashoffset:0}to{%sstroke-dasharray:8 6;stroke-dashoffset:-14}}\n", lit, lit)
	default:
		step, loop := motionTiming(n)
		ramp := max(step/6, 1)
		dur := csSeconds(loop)
		for i := 1; i <= n; i++ {
			a, e := (i-1)*step, i*step
			fmt.Fprintf(&b, ".wire.s%d .base{animation:b%d %s linear infinite}.wire.s%d .glow{animation:g%d %s linear infinite}.cap.s%d{animation:c%d %s linear infinite}.wire.s%d .ah{animation:h%d %s linear infinite}\n", i, i, dur, i, i, dur, i, i, dur, i, i, dur)
			fmt.Fprintf(&b, "@keyframes h%d{%s}\n", i, bounceFrames(a+step*60/100, step, loop)) // the head bounces as the glow arrives
			fmt.Fprintf(&b, "@keyframes b%d{%s}\n", i, litFrames(a, e, ramp, loop, col("stroke", motionDim, "dim")+";stroke-width:2", col("stroke", motionLit, "lit")+";stroke-width:3"))
			fmt.Fprintf(&b, "@keyframes c%d{%s}\n", i, litFrames(a, e, ramp, loop, col("fill", "#94a3b8", "capdim"), col("fill", "#ffffff", "caplit")))
			fmt.Fprintf(&b, "@keyframes g%d{%s%s{stroke-dashoffset:10}%s{stroke-dashoffset:-100}100%%{stroke-dashoffset:-100}}\n", i, zeroFrame(a), pct(a, loop), pct(e, loop))
		}
	}
	b.WriteString("@media (prefers-reduced-motion: reduce){.base,.glow,.cap,.ah{animation:none!important}}\n")
	b.WriteString("</style>\n")
	return b.String()
}

// zeroFrame starts the 0% frame list for a glow whose window does not start at 0.
func zeroFrame(a int) string {
	if a == 0 {
		return ""
	}
	return "0%,"
}

// litFrames returns the keyframes of a property that is dim, lights for the
// window [a,e) with a short ramp each side, and is dim again.
func litFrames(a, e, ramp, loop int, dim, lit string) string {
	var b strings.Builder
	if a > 0 {
		fmt.Fprintf(&b, "0%%{%s}", dim)
	}
	fmt.Fprintf(&b, "%s{%s}%s{%s}%s{%s}%s{%s}100%%{%s}", pct(a, loop), dim, pct(a+ramp, loop), lit, pct(e, loop), lit, pct(e+ramp, loop), dim, dim)
	return b.String()
}

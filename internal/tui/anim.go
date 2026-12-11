package tui

import (
	"math/rand"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Animation constants measured from Claude Code (docs/tui-reference.md §9):
// six spinner glyphs advancing roughly every 120–250ms with some jitter, a
// display verb that persists for a few seconds, and a tip line that rotates
// more slowly.

// AnimFrames are the spinner glyphs in rotation order.
var AnimFrames = []string{"·", "✢", "✳", "✶", "✻", "✽"}

// animFrameInterval is the base frame period.
const animFrameInterval = 150 * time.Millisecond

// animFrameJitter bounds the per-frame random delay.
const animFrameJitter = 100 * time.Millisecond

// verbInterval is how long one working verb stays on screen.
const verbInterval = 4 * time.Second

// tipInterval is how long one tip stays on screen.
const tipInterval = 8 * time.Second

// animTickMsg drives the working-state animation.
type animTickMsg struct{}

// WorkingVerbs are the present-participle labels shown next to the spinner.
// The list mirrors the captured vocabulary; some entries are duplicated so the
// rotation feels varied rather than strictly cyclic.
var WorkingVerbs = []string{
	"Pondering", "Brewing", "Noodling", "Cogitating", "Simmering",
	"Marinating", "Boondoggling", "Orbiting", "Clauding", "Brewing",
	"Mulling", "Crunching", "Herding", "Vibing", "Spelunking",
}

// WorkingTips rotate under the spinner while a turn runs.
var WorkingTips = []string{
	`Tip: Say "fan out subagents" to run work in parallel`,
	`Tip: /loop runs a prompt on repeat, like checking a deploy or a PR`,
	"Tip: Press shift+tab to cycle autonomy modes",
	"Tip: Press esc to interrupt the current turn",
	"Tip: Ask for a plan first in guided mode to steer smaller models",
}

// animTick schedules the next animation frame.
func (m model) animTick() tea.Cmd {
	d := animFrameInterval + time.Duration(rand.Int63n(int64(animFrameJitter)))
	return tea.Tick(d, func(time.Time) tea.Msg { return animTickMsg{} })
}

// advanceAnimation moves the glyph forward, rotating the verb and tip on their
// own slower timers. It mutates the model in place during Update.
func (m *model) advanceAnimation(now time.Time) {
	// Glyph: advance one step each tick.
	m.animFrame = (m.animFrame + 1) % len(AnimFrames)
	m.lastFrame = now

	// Verb: rotate when its window elapses.
	if now.Sub(m.verbStart) >= verbInterval {
		m.verb = nextRotating(m.verb, WorkingVerbs)
		m.verbStart = now
	}

	// Tip: rotate on the slow timer.
	if now.Sub(m.tipStart) >= tipInterval {
		m.tip = nextRotating(m.tip, WorkingTips)
		m.tipStart = now
	}
}

// nextRotating returns the entry after current, or the first entry when the
// current value is unknown.
func nextRotating(current string, list []string) string {
	for i, v := range list {
		if v == current {
			return list[(i+1)%len(list)]
		}
	}
	return list[0]
}

// spinnerGlyph returns the current animation frame.
func (m model) spinnerGlyph() string {
	if m.animFrame < 0 || m.animFrame >= len(AnimFrames) {
		return AnimFrames[0]
	}
	return AnimFrames[m.animFrame]
}

// randomVerbStart picks an initial verb so sessions do not all start identical.
func randomVerbStart() (string, time.Time) {
	now := time.Now()
	return WorkingVerbs[rand.Intn(len(WorkingVerbs))], now
}

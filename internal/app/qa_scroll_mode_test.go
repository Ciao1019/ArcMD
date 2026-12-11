package app

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func setQAScrollChoice(t *testing.T, a *App, tt *ui.Tester, current, next string) {
	t.Helper()
	a.openSettings(tabAppearance)
	scrollSettingsTo(t, tt, current)
	if err := tt.Click(current); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(next); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
}

func qaScrollModeFixture(a *App, tt *ui.Tester) *qaSession {
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Resize(1200, 880)
	s := a.qaSession(a.state.ActiveSpace().ID)
	var history strings.Builder
	for i := range 110 {
		fmt.Fprintf(&history, "Earlier paragraph %03d.\n\n", i)
	}
	s.turns = []*qaTurn{{question: "Earlier question", answer: history.String()}}
	tt.Key(ui.Cmd, ui.KeyJ)
	settle(tt)
	return s
}

func qaScrollModeAnchor(t *testing.T, tt *ui.Tester, s *qaSession) func(string) {
	t.Helper()
	view := qaTextBounds(t, tt, "助手对话")
	first, last := s.list.Visible()
	for i := first; i >= 0 && i < last; i++ {
		r := s.rows[i]
		if r.kind != qaAnswerRow {
			continue
		}
		text := r.turn.view.blocks[r.index].text
		before, ok := tt.Find(text)
		if !ok || before.Y < view.Y || before.Y+before.H > view.Y+view.H {
			continue
		}
		return func(phase string) {
			t.Helper()
			after, ok := tt.Find(text)
			if !ok || math.Abs(float64(after.Y-before.Y)) > 0.5 {
				t.Fatalf("%s moved %q from %.1f to %.1f (visible=%v)", phase, text, before.Y, after.Y, ok)
			}
		}
	}
	t.Fatalf("not enough visible history to check the anchor (rows %d..%d)", first, last)
	return nil
}

func TestQAScrollModeSettingsAndStreaming(t *testing.T) {
	for _, tc := range []struct {
		mode  prefs.AssistantScrollMode
		label string
	}{
		{prefs.AssistantScrollAlways, "发送后总是跟随"},
		{prefs.AssistantScrollManual, "只手动滚动"},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			a, tt := qaApp(t, &scripted{})
			const question, first, second, third = "New question", "First stream marker.", "Second stream marker.", "Last stream marker."
			parts := qaScrollReply{
				strings.Repeat("First batch line.\n\n", 3) + first,
				"\n\n" + strings.Repeat("Second batch line.\n\n", 28) + second,
				"\n\n" + strings.Repeat("Last batch line.\n\n", 20) + third,
			}
			a.qa.provider = func(agent.Settings) agent.Provider { return parts }
			var queued []func()
			a.qa.deliver = func(fn func()) { queued = append(queued, fn) }
			s := qaScrollModeFixture(a, tt)
			view := qaTextBounds(t, tt, "助手对话")
			tt.Scroll(view.Center(), 0, -480)
			if s.list.AtEnd() {
				t.Fatal("fixture did not scroll up")
			}
			hold := qaScrollModeAnchor(t, tt, s)
			beforeList := s.list
			setQAScrollChoice(t, a, tt, "智能跟随", tc.label)
			hold("changing the setting")
			if (s.list != beforeList) != (tc.mode == prefs.AssistantScrollManual) {
				t.Fatal("the list should remount only when crossing the manual boundary")
			}
			if len(queued) != 0 || a.prefs.AssistantFollowMode() != tc.mode {
				t.Fatal("the settings change unexpectedly sent a question or did not take effect")
			}
			reloaded, err := New(a.cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(reloaded.closePlugins)
			if got := reloaded.prefs.AssistantFollowMode(); got != tc.mode {
				t.Fatalf("the setting did not survive a restart: got %q, want %q", got, tc.mode)
			}

			if err := tt.Click("问题"); err != nil {
				t.Fatal(err)
			}
			tt.Type(question)
			send := func() {
				t.Helper()
				if err := tt.Click("发送 (Enter)"); err != nil {
					t.Fatal(err)
				}
				qaAdvance(tt, 250*time.Millisecond)
			}
			send()
			if len(s.turns) != 2 || s.turns[1].question != question {
				t.Fatal("the native composer did not submit the new question")
			}
			visible := func(text string) bool {
				r, ok := tt.Find(text)
				return ok && r.Y >= view.Y-0.5 && r.Y+r.H <= view.Y+view.H+0.5
			}
			release := func(text string) {
				t.Helper()
				turn := s.turns[1]
				for len(queued) != 0 && !strings.HasSuffix(turn.answer, text) {
					queued[0]()
					queued = queued[1:]
				}
				qaAdvance(tt, time.Second)
				if !strings.HasSuffix(turn.displayAnswer(), text) || !turn.running {
					t.Fatalf("expected %q as a displayed partial reply", text)
				}
			}
			if tc.mode == prefs.AssistantScrollAlways {
				if !visible(question) || !s.list.AtEnd() {
					t.Fatal("always mode did not reach the new question from history")
				}
				release(first)
				if !visible(first) {
					t.Fatal("always mode failed to follow the first reply batch")
				}
				tt.Scroll(view.Center(), 0, -480)
				hold = qaScrollModeAnchor(t, tt, s)
			} else {
				hold("sending in manual mode")
				release(first)
				hold("first reply batch in manual mode")
				if err := tt.Click("回到最新"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if !s.list.AtEnd() || !visible(first) {
					t.Fatal("the explicit jump did not work in manual mode")
				}
				hold = qaScrollModeAnchor(t, tt, s)
			}
			release(second)
			hold("next batch after manually choosing a position")
			if visible(second) {
				t.Fatal("the next batch should not chase a manually controlled viewport")
			}
			if err := tt.Click("回到最新"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !visible(second) {
				t.Fatal("the explicit jump did not show the second batch")
			}
			release(third)
			if visible(third) != (tc.mode == prefs.AssistantScrollAlways) {
				t.Fatal("only automatic modes should resume following after an explicit jump")
			}
			for _, f := range queued {
				f()
			}
			qaSettle(t, tt, s.turns[1])
		})
	}
}

func TestQAScrollModeSwitchPreservesDraftAndRestoresSmartAtEnd(t *testing.T) {
	const draft, answer = "An unsent draft", "A new visible reply."
	a, tt := qaApp(t, &scripted{steps: []func(agent.Request) agent.Message{reply(answer)}})
	s := qaScrollModeFixture(a, tt)
	view := qaTextBounds(t, tt, "助手对话")
	if !s.list.AtEnd() {
		t.Fatal("fixture did not start at the bottom")
	}
	tt.Type(draft)
	setQAScrollChoice(t, a, tt, "智能跟随", "只手动滚动")
	if !s.list.AtEnd() || a.qa.input != draft || len(s.turns) != 1 {
		t.Fatal("switching to manual changed the position or submitted the draft")
	}
	setQAScrollChoice(t, a, tt, "只手动滚动", "智能跟随")
	if !s.list.AtEnd() || a.qa.input != draft || len(s.turns) != 1 {
		t.Fatal("switching back to smart changed the position or submitted the draft")
	}
	if err := tt.Click("问题"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if len(s.turns) != 2 || s.turns[1].question != draft {
		t.Fatal("the preserved draft could not be sent")
	}
	qaSettle(t, tt, s.turns[1])
	r, ok := tt.Find(answer)
	if !ok || !s.list.AtEnd() || r.Y+r.H > view.Y+view.H+0.5 {
		t.Fatal("smart mode did not follow after being restored at the bottom")
	}

	// A fresh session still displays its first question under manual mode.
	a.clearQA()
	settle(tt)
	setQAScrollChoice(t, a, tt, "智能跟随", "只手动滚动")
	if err := tt.Click("问题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("First in a fresh thread")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, ok := tt.Find("First in a fresh thread"); !ok {
		t.Fatal("manual mode failed to display the new conversation")
	}
}

func TestQAScrollModeRemountPreservesIMEComposition(t *testing.T) {
	a, tt := qaApp(t, &scripted{})
	s := qaScrollModeFixture(a, tt)
	if err := tt.Click("问题"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("zhao", 4)
	client := tt.TextInputState().Client
	if client == nil {
		t.Fatal("the composer did not register an input client")
	}
	before, marked := client.MarkedRange()
	if !marked || before.Start >= before.End {
		t.Fatal("the native input did not enter IME composition")
	}
	oldList := s.list
	// Apply the preference while the composer has focus. The settings
	// dialog itself takes focus, independently of the list remount.
	a.prefs.AssistantScrollMode = prefs.AssistantScrollManual
	a.savePrefs()
	tt.Frame()
	if oldList == s.list || !tt.Focused("问题") {
		t.Fatal("remount did not occur or stole focus from the composer")
	}
	if current := tt.TextInputState().Client; current == nil {
		t.Fatal("the remount dropped the active input client")
	}
	after, marked := tt.TextInputState().Client.MarkedRange()
	if !marked || after != before {
		t.Fatal("remount discarded the text currently composed by the IME")
	}
	tt.Type("朝")
	if a.qa.input != "朝" || len(s.turns) != 1 {
		t.Fatal("the focused input did not commit normally after remount")
	}
}

func TestQAScrollModeCloseAtBottomSwitchToManualReopen(t *testing.T) {
	const followUp, replyEnd = "Manual follow-up", "Manual reply tail."
	a, tt := qaApp(t, &scripted{steps: []func(agent.Request) agent.Message{
		reply(strings.Repeat("Manual reply paragraph.\n\n", 24) + replyEnd),
	}})
	s := qaScrollModeFixture(a, tt)
	if !s.list.AtEnd() {
		t.Fatal("fixture did not start at the bottom")
	}
	a.toggleQA()
	settle(tt)
	setQAScrollChoice(t, a, tt, "智能跟随", "只手动滚动")
	a.toggleQA()
	settle(tt)
	if !s.list.AtEnd() || tt.HasText("Earlier paragraph 000.") {
		t.Fatalf("reopening in manual mode lost the bottom reading anchor: atEnd=%v", s.list.AtEnd())
	}
	hold := qaScrollModeAnchor(t, tt, s)
	if err := tt.Click("问题"); err != nil {
		t.Fatal(err)
	}
	tt.Type(followUp)
	tt.Key(0, ui.KeyEnter)
	qaSettle(t, tt, s.turns[1])
	hold("subsequent manual-mode reply after bottom reopen")
	if s.list.AtEnd() || tt.HasText(replyEnd) {
		t.Fatal("manual mode auto-followed after restoring the bottom position")
	}
}

func TestQAScrollModeAnimatedStreamingAndInterrupt(t *testing.T) {
	a, tt := qaApp(t, &scripted{})
	tt.Resize(1200, 880)
	// Keep ReduceMotion = false to exercise smooth follow gliding and reveal animation.
	const question, first, second, third = "Animated question", "Animated batch 1.", "Animated batch 2.", "Animated batch 3."
	parts := qaScrollReply{
		strings.Repeat("Animated one.\n\n", 4) + first,
		"\n\n" + strings.Repeat("Animated two.\n\n", 26) + second,
		"\n\n" + strings.Repeat("Animated three.\n\n", 18) + third,
	}
	a.qa.provider = func(agent.Settings) agent.Provider { return parts }
	var queued []func()
	a.qa.deliver = func(fn func()) { queued = append(queued, fn) }

	s := a.qaSession(a.state.ActiveSpace().ID)
	var history strings.Builder
	for i := range 90 {
		fmt.Fprintf(&history, "Earlier animated paragraph %03d.\n\n", i)
	}
	s.turns = []*qaTurn{{question: "Initial", answer: history.String()}}
	a.prefs.AssistantScrollMode = prefs.AssistantScrollAlways
	a.savePrefs()
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Advance(slide)
	qaAdvance(tt, 200*time.Millisecond)

	view := qaTextBounds(t, tt, "助手对话")
	tt.Scroll(view.Center(), 0, -600)
	qaAdvance(tt, 100*time.Millisecond)
	if s.list.AtEnd() {
		t.Fatal("could not scroll away from end")
	}
	if err := tt.Click("问题"); err != nil {
		t.Fatal(err)
	}
	tt.Type(question)
	if err := tt.Click("发送 (Enter)"); err != nil {
		t.Fatal(err)
	}
	qaAdvance(tt, 600*time.Millisecond)
	if !s.list.AtEnd() || !tt.HasText(question) {
		t.Fatal("always mode with animations did not jump to the sent question")
	}
	turn := s.turns[1]
	release := func(marker string) {
		t.Helper()
		for len(queued) > 0 && !strings.HasSuffix(turn.answer, marker) {
			queued[0]()
			queued = queued[1:]
		}
		qaAdvance(tt, 1500*time.Millisecond)
	}
	release(first)
	if !s.list.AtEnd() || !tt.HasText(first) {
		t.Fatal("always mode with animations did not follow batch 1")
	}
	tt.Scroll(view.Center(), 0, -500)
	qaAdvance(tt, 100*time.Millisecond)
	hold := qaScrollModeAnchor(t, tt, s)
	release(second)
	hold("scrolling up during animated stream")
	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	qaAdvance(tt, 300*time.Millisecond)
	for _, fn := range queued {
		fn()
	}
	qaSettle(t, tt, turn)
	qaAdvance(tt, 500*time.Millisecond)
	if !s.list.AtEnd() || !tt.HasText(third) {
		t.Fatal("jumping to latest did not resume animated following")
	}
}

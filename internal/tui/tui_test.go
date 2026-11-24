package tui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rjbs/loosethreads/internal/store"
	"github.com/rjbs/loosethreads/internal/thread"
)

var now = time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)

// fixture describes one thread to seed: project id, title, and state.
type fixture struct {
	project string
	title   string
	state   thread.State
}

// newModel seeds a store with the fixtures, starting on the project with
// id start, and sizes the model so the detail pane is visible.
func newModel(t *testing.T, start string, fixtures ...fixture) (*Model, *store.Store) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	tick := now
	for _, f := range fixtures {
		p, err := s.Project(f.project)
		if err != nil {
			t.Fatal(err)
		}
		th := &thread.Thread{State: thread.Open, Body: f.title + "\n\nbody of " + f.title + "\n"}
		if err := s.Create(p, th, tick); err != nil {
			t.Fatal(err)
		}
		if f.state != thread.Open {
			th.SetState(f.state, tick)
			if err := s.Save(p, th); err != nil {
				t.Fatal(err)
			}
		}
		tick = tick.Add(24 * time.Hour) // distinct ids that sort in fixture order
	}
	m, err := New(s, start)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return now }
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	return m, s
}

// press sends each key: single runes as rune keys, longer names as the
// matching special key.
func press(m *Model, keys ...string) tea.Cmd {
	var last tea.Cmd
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		case "ctrl+j":
			msg = tea.KeyMsg{Type: tea.KeyCtrlJ}
		case "alt+enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter, Alt: true}
		case "ctrl+r":
			msg = tea.KeyMsg{Type: tea.KeyCtrlR}
		case "ctrl+_":
			msg = tea.KeyMsg{Type: tea.KeyCtrlUnderscore}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		_, last = m.Update(msg)
	}
	return last
}

func typeText(m *Model, s string) {
	for _, r := range s {
		press(m, string(r))
	}
}

func checkView(t *testing.T, name string, m *Model, wantAll []string, wantNone []string) {
	t.Helper()
	v := stripANSI(m.View())
	for _, w := range wantAll {
		if !strings.Contains(v, w) {
			t.Errorf("%s: view lacks %q:\n%s", name, w, v)
		}
	}
	for _, w := range wantNone {
		if strings.Contains(v, w) {
			t.Errorf("%s: view should not contain %q:\n%s", name, w, v)
		}
	}
}

// checkRow asserts that the list has a row for the thread titled title,
// marked with glyph (a state's glyph, or " " for open) before its id.
func checkRow(t *testing.T, name string, m *Model, title, glyph string) {
	t.Helper()
	row := regexp.MustCompile(regexp.QuoteMeta(glyph) + ` [a-z0-9]{4,6} +` + regexp.QuoteMeta(title) + `\s`)
	v := stripANSI(m.View())
	if !row.MatchString(v) {
		t.Errorf("%s: no row for %q marked %q:\n%s", name, title, glyph, v)
	}
}

func checkState(t *testing.T, name string, s *store.Store, project, title string, want thread.State) {
	t.Helper()
	p, err := s.LookupProject(project)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	ths, _ := s.Threads(p)
	for _, th := range ths {
		if th.Title() == title {
			if th.State != want {
				t.Errorf("%s: %q is %s, want %s", name, title, th.State, want)
			}
			return
		}
	}
	t.Errorf("%s: no thread titled %q in %s", name, title, project)
}

const (
	projA = "github.com/rjbs/alpha"
	projB = "github.com/rjbs/beta"
)

// nameA and nameB are the names the projects get, which is all the
// browser shows of them unless renamed.
var (
	nameA = store.DefaultName(projA)
	nameB = store.DefaultName(projB)
)

// checkHeader renames projA to name (unless empty), and checks the
// header for the strings in wantAll and not those in wantNone.
func checkHeader(t *testing.T, name string, rename string, wantAll, wantNone []string) {
	t.Helper()
	m, s := newModel(t, projA, fixture{projA, "One", thread.Open})
	if rename != "" {
		if err := s.RenameProject(projA, rename); err != nil {
			t.Fatal(err)
		}
		m.Update(tickMsg{})
	}
	header, _, _ := strings.Cut(stripANSI(m.View()), "\n")
	for _, w := range wantAll {
		if !strings.Contains(header, w) {
			t.Errorf("%s: header %q lacks %q", name, header, w)
		}
	}
	for _, w := range wantNone {
		if strings.Contains(header, w) {
			t.Errorf("%s: header %q should not contain %q", name, header, w)
		}
	}
}

func TestHeaderShowsIDOnlyWhenRenamed(t *testing.T) {
	checkHeader(t, "default name", "", []string{nameA}, []string{projA})
	checkHeader(t, "renamed", "Alpha Project", []string{"Alpha Project", projA}, nil)
}

func TestListAndDetail(t *testing.T) {
	m, _ := newModel(t, projA,
		fixture{projA, "Alpha one", thread.Open},
		fixture{projA, "Alpha two", thread.Open},
		fixture{projA, "Alpha closed", thread.Done},
		fixture{projB, "Beta one", thread.Open},
	)
	checkView(t, "initial", m,
		[]string{nameA, "Alpha one", "Alpha two", "body of Alpha one"},
		[]string{"Alpha closed", "Beta one", "body of Alpha two"})

	press(m, "enter")
	checkView(t, "reading", m, []string{"body of Alpha one", "· open · created"}, []string{"Alpha two"})
	press(m, "j")
	checkView(t, "moved down", m, []string{"body of Alpha two"}, []string{"body of Alpha one"})
	press(m, "esc")

	press(m, "!")
	checkView(t, "show closed", m, []string{"Alpha closed", "(showing closed)"}, nil)
	press(m, "!")
	checkView(t, "hide closed", m, nil, []string{"Alpha closed"})
}

func TestStateToggles(t *testing.T) {
	m, s := newModel(t, projA,
		fixture{projA, "One", thread.Open},
		fixture{projA, "Two", thread.Open},
	)
	press(m, "d")
	checkState(t, "done", s, projA, "One", thread.Done)
	checkView(t, "done hidden, status shown", m, []string{": done", "Two"}, []string{"body of One"})

	press(m, "!", "k", "d") // show closed, move to One, toggle back
	checkState(t, "reopened", s, projA, "One", thread.Open)

	press(m, "x")
	checkState(t, "abandoned", s, projA, "One", thread.Abandoned)
	press(m, "x")
	checkState(t, "unabandoned", s, projA, "One", thread.Open)
}

func TestCloseWithNote(t *testing.T) {
	m, s := newModel(t, projA,
		fixture{projA, "Decide thing", thread.Open},
		fixture{projA, "Other", thread.Open},
	)
	press(m, "D")
	checkView(t, "prompt", m, []string{"done, because:"}, nil)
	typeText(m, "chose option B")
	press(m, "enter")
	checkState(t, "done", s, projA, "Decide thing", thread.Done)
	checkView(t, "hidden after own close", m, []string{"Other"}, []string{"Decide thing"})

	p, _ := s.LookupProject(projA)
	ths, _ := s.Threads(p)
	if !strings.HasSuffix(ths[0].Body, "(human):**\nDone: chose option B\n") {
		t.Errorf("note not appended: %q", ths[0].Body)
	}

	press(m, "%")
	checkView(t, "abandon prompt", m, []string{"abandon, because:"}, nil)
	press(m, "esc")
	checkState(t, "esc cancels", s, projA, "Other", thread.Open)

	press(m, "!", "k") // show closed, move up to the done one
	press(m, "D")
	checkView(t, "reopen prompt on a done thread", m, []string{"reopen, because:"}, nil)
	typeText(m, "came back")
	press(m, "enter")
	checkState(t, "reopened", s, projA, "Decide thing", thread.Open)
}

func TestAdd(t *testing.T) {
	m, s := newModel(t, projA, fixture{projA, "Existing", thread.Open})

	press(m, "a")
	checkView(t, "prompt", m, []string{"title:"}, nil)
	typeText(m, "Brand new: item")
	press(m, "enter")
	checkState(t, "created", s, projA, "Brand new: item", thread.Open)
	checkView(t, "selected after add", m, []string{"added "}, nil)
	if got := m.selected().Title(); got != "Brand new: item" {
		t.Errorf("selected %q after add", got)
	}
	if m.selected().Origin != thread.OriginHuman {
		t.Errorf("origin %q, want human", m.selected().Origin)
	}

	press(m, "a")
	typeText(m, "   ")
	press(m, "enter")
	if m.mode != modeAdd {
		t.Error("blank title should not leave add mode")
	}
	press(m, "esc")
	if m.mode != modeThreads {
		t.Error("esc should cancel add")
	}
}

func TestAddCreatesProject(t *testing.T) {
	m, s := newModel(t, "github.com/rjbs/fresh", fixture{projA, "Elsewhere", thread.Open})
	checkView(t, "virtual project shown", m, []string{"github.com/rjbs/fresh"}, []string{"Elsewhere"})
	if _, err := s.LookupProject("github.com/rjbs/fresh"); err == nil {
		t.Fatal("project should not exist before add")
	}
	press(m, "a")
	typeText(m, "First")
	press(m, "enter")
	checkState(t, "created in fresh project", s, "github.com/rjbs/fresh", "First", thread.Open)
}

func TestProjectSwitching(t *testing.T) {
	m, _ := newModel(t, projA,
		fixture{projA, "Alpha one", thread.Open},
		fixture{projB, "Beta one", thread.Open},
		fixture{projB, "Beta two", thread.Done},
	)
	press(m, "]")
	checkView(t, "next project", m, []string{nameB, "Beta one"}, []string{"Alpha one", "Beta two"})
	press(m, "]")
	checkView(t, "wraps", m, []string{nameA}, nil)
	press(m, "[")
	checkView(t, "previous", m, []string{nameB}, nil)

	press(m, "p")
	checkView(t, "picker", m, []string{"projects", "1    " + store.DefaultName(projA), "1    " + store.DefaultName(projB)}, nil)
	press(m, "k", "enter")
	checkView(t, "picked", m, []string{nameA, "Alpha one"}, nil)
}

func TestMoveThread(t *testing.T) {
	m, s := newModel(t, projA,
		fixture{projA, "Alpha one", thread.Open},
		fixture{projA, "Alpha two", thread.Open},
		fixture{projB, "Beta one", thread.Open},
	)
	press(m, "m")
	checkView(t, "picker asks where", m, []string{"move: Alpha one", "to which project?", "enter: move here"}, nil)
	press(m, "esc")
	checkView(t, "esc cancels", m, []string{"Alpha one", "Alpha two"}, nil)
	checkState(t, "still in alpha", s, projA, "Alpha one", thread.Open)
	if m.moving != nil {
		t.Error("esc should forget the thread being moved")
	}

	press(m, "m", "enter")
	checkView(t, "same project is a no-op", m, []string{"is already in", "Alpha one"}, nil)
	checkState(t, "unmoved", s, projA, "Alpha one", thread.Open)

	press(m, "m", "j", "enter")
	checkState(t, "moved", s, projB, "Alpha one", thread.Open)
	checkView(t, "gone from alpha", m, []string{"moved to " + store.DefaultName(projB), "Alpha two", nameA}, []string{"Alpha one"})
	if m.mode != modeThreads {
		t.Errorf("mode %d after move, want threads", m.mode)
	}
	press(m, "]")
	checkView(t, "present in beta", m, []string{"Alpha one", "Beta one"}, nil)

	// Moving into a project the picker shows but which has no directory
	// yet creates it, as adding does.
	m, s = newModel(t, "github.com/rjbs/fresh", fixture{projA, "Wanderer", thread.Open})
	press(m, "]", "m", "j", "enter")
	checkState(t, "moved into fresh project", s, "github.com/rjbs/fresh", "Wanderer", thread.Open)
}

func TestPathIdentityWarning(t *testing.T) {
	m, _ := newModel(t, "/Users/someone/code/thing", fixture{"/Users/someone/code/thing", "One", thread.Open})
	checkView(t, "path warning", m, []string{warningGlyph + " project identified by path alone", "One"}, nil)
	if got, want := m.list.Height(), m.bodyHeight()-3; got != want {
		t.Errorf("list height %d with a one-line warning box, want %d", got, want)
	}
	press(m, "p")
	checkView(t, "not in picker", m, nil, []string{"path alone"})
	press(m, "esc")

	m2, _ := newModel(t, projA, fixture{projA, "One", thread.Open})
	checkView(t, "remote identity has no warning", m2, nil, []string{"path alone", warningGlyph})
	if got, want := m2.list.Height(), m2.bodyHeight(); got != want {
		t.Errorf("list height %d without warnings, want %d", got, want)
	}
}

// stripANSI removes color escapes so widths can be measured.
var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

func TestEveryThemeFitsTheTerminal(t *testing.T) {
	long := strings.Repeat("word ", 60)
	for _, name := range ThemeNames() {
		for _, width := range []int{60, 80, 100, 141} {
			m, _ := newModel(t, "/Users/x/proj",
				fixture{"/Users/x/proj", "A thread with a rather long title that will need truncating " + long, thread.Open},
				fixture{"/Users/x/proj", "Short", thread.Done},
			)
			th, _ := LookupTheme(name)
			m.SetTheme(th)
			m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
			view := stripANSI(m.View())
			lines := strings.Split(view, "\n")
			if len(lines) != 20 {
				t.Errorf("%s @%d: %d lines, want 20", name, width, len(lines))
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w > width {
					t.Errorf("%s @%d: line %d is %d wide:\n%s", name, width, i, w, line)
				}
			}
			if !strings.Contains(view, headerGlyph) {
				t.Errorf("%s: header lacks the glyph", name)
			}
			for _, mode := range []string{"?", "p", "c", "enter"} {
				press(m, mode)
				lines := strings.Split(stripANSI(m.View()), "\n")
				if len(lines) != 20 {
					t.Errorf("%s @%d after %q: %d lines, want 20", name, width, mode, len(lines))
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w > width {
						t.Errorf("%s @%d after %q: line %d is %d wide", name, width, mode, i, w)
					}
				}
				press(m, "esc")
			}
		}
	}
}

func TestHelpAndQuit(t *testing.T) {
	m, _ := newModel(t, projA, fixture{projA, "One", thread.Open})
	press(m, "?")
	checkView(t, "help", m, []string{"press any key to return", "Moving around", "Threads", "hard refresh", "$LOOSETHREADS_HOME"}, nil)
	press(m, "x")
	checkView(t, "back", m, []string{"One"}, []string{"press any key"})

	cmd := press(m, "q")
	if cmd == nil {
		t.Fatal("q should produce a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q should quit")
	}
}

func TestEmptyStore(t *testing.T) {
	m, _ := newModel(t, "")
	checkView(t, "empty", m, []string{"no projects"}, nil)
	press(m, "d", "x", "e", "]", "a")
	if m.err == nil {
		t.Error("add with no project should set an error")
	}
}

// External changes: another process writing to the store.

func externalAdd(t *testing.T, s *store.Store, project, title string, at time.Time) *thread.Thread {
	t.Helper()
	p, err := s.Project(project)
	if err != nil {
		t.Fatal(err)
	}
	th := &thread.Thread{State: thread.Open, Body: title + "\n"}
	if err := s.Create(p, th, at); err != nil {
		t.Fatal(err)
	}
	return th
}

func externalSetState(t *testing.T, s *store.Store, project string, th *thread.Thread, state thread.State) {
	t.Helper()
	p, err := s.LookupProject(project)
	if err != nil {
		t.Fatal(err)
	}
	th.SetState(state, now)
	if err := s.Save(p, th); err != nil {
		t.Fatal(err)
	}
}

func tickOnce(m *Model) { m.Update(tickMsg{}) }

func TestLiveUpdates(t *testing.T) {
	m, s := newModel(t, projA, fixture{projA, "Original", thread.Open})
	checkView(t, "count", m, []string{"1 open"}, nil)

	added := externalAdd(t, s, projA, "Added elsewhere", now.Add(48*time.Hour))
	checkView(t, "not yet polled", m, nil, []string{"Added elsewhere"})
	tickOnce(m)
	checkView(t, "appears after poll", m, []string{"Added elsewhere", "2 open"}, nil)

	externalSetState(t, s, projA, added, thread.Done)
	tickOnce(m)
	checkView(t, "externally closed lingers, struck", m, []string{"1 open"}, nil)
	checkRow(t, "externally closed lingers, struck", m, "Added elsewhere", "✓")

	tickOnce(m)
	checkRow(t, "still lingers on a quiet poll", m, "Added elsewhere", "✓")

	press(m, "ctrl+r")
	checkView(t, "hard refresh hides it", m, []string{"Original"}, []string{"Added elsewhere"})

	// Created and closed between polls: never shown.
	ghost := externalAdd(t, s, projA, "Ghost", now.Add(72*time.Hour))
	externalSetState(t, s, projA, ghost, thread.Abandoned)
	tickOnce(m)
	checkView(t, "never-seen closed thread hidden", m, nil, []string{"Ghost"})
}

func TestLocalCloseHidesImmediately(t *testing.T) {
	m, s := newModel(t, projA,
		fixture{projA, "One", thread.Open},
		fixture{projA, "Two", thread.Open},
	)
	press(m, "d")
	checkView(t, "own close hides", m, []string{"Two", "1 open"}, []string{"One"})

	// Someone else closes Two while we watch: it lingers.
	p, _ := s.LookupProject(projA)
	ths, _ := s.Threads(p)
	for _, th := range ths {
		if th.Title() == "Two" {
			externalSetState(t, s, projA, th, thread.Done)
		}
	}
	tickOnce(m)
	checkView(t, "other's close lingers", m, []string{"0 open"}, nil)
	checkRow(t, "other's close lingers", m, "Two", "✓")
}

func TestProjectSwitchResetsSticky(t *testing.T) {
	m, s := newModel(t, projA,
		fixture{projA, "Alpha one", thread.Open},
		fixture{projB, "Beta one", thread.Open},
	)
	p, _ := s.LookupProject(projA)
	ths, _ := s.Threads(p)
	externalSetState(t, s, projA, ths[0], thread.Done)
	tickOnce(m)
	checkRow(t, "lingers", m, "Alpha one", "✓")

	press(m, "]", "[")
	checkView(t, "gone after leaving and returning", m, []string{nameA}, []string{"Alpha one"})
}

// Filtering.

var filterFixtures = []fixture{
	{projA, "Maximize coverage", thread.Open},
	{projA, "Minor fix", thread.Open},
	{projA, "Taxonomy", thread.Open},
	{projB, "Beta max", thread.Open},
	{projB, "Beta other", thread.Open},
}

// checkFilter starts on project A of filterFixtures, presses keys, and
// checks the view.
func checkFilter(t *testing.T, name string, keys []string, wantAll, wantNone []string) {
	t.Helper()
	m, _ := newModel(t, projA, filterFixtures...)
	press(m, keys...)
	checkView(t, name, m, wantAll, wantNone)
}

func TestFilter(t *testing.T) {
	all := []string{"Maximize coverage", "Minor fix", "Taxonomy"}
	others := []string{"Minor fix", "Taxonomy"}
	typed := []string{"/", "m", "a", "x"}
	applied := append(typed, "enter")

	checkFilter(t, "filters as typed", typed, []string{"Maximize coverage"}, others)
	checkFilter(t, "applied, shown", applied,
		[]string{"Maximize coverage", "Filter: max", "ctrl-/: unfilter"}, others)
	checkFilter(t, "navigating keeps it", append(applied, "j", "k"),
		[]string{"Maximize coverage", "Filter: max"}, others)
	checkFilter(t, "ctrl-/ clears applied", append(applied, "ctrl+_"), all, []string{"Filter:"})
	checkFilter(t, "ctrl-/ clears typed", append(typed, "ctrl+_"), all, []string{"Filter:"})
	checkFilter(t, "esc clears applied", append(applied, "esc"), all, []string{"Filter:"})
	checkFilter(t, "project switch clears", append(applied, "]", "["), all, []string{"Filter:"})
	checkFilter(t, "picker clears", append(applied, "p", "esc"), all, []string{"Filter:"})
	checkFilter(t, "picker filter", []string{"p", "/", "b", "enter"},
		[]string{nameB, "Filter: b"}, []string{"1    " + nameA})
	checkFilter(t, "picker filter cleared on leaving", []string{"p", "/", "b", "enter", "esc", "p"},
		[]string{nameA, nameB}, []string{"Filter:"})
}

func TestFilterSurvivesReload(t *testing.T) {
	m, s := newModel(t, projA, filterFixtures...)
	press(m, "/", "m", "a", "x", "enter")
	externalAdd(t, s, projA, "Max out", now.Add(240*time.Hour))
	externalAdd(t, s, projA, "Unrelated", now.Add(264*time.Hour))
	tickOnce(m)
	checkView(t, "reload refilters", m,
		[]string{"Maximize coverage", "Max out", "Filter: max"}, []string{"Minor fix", "Unrelated"})
}

func TestAddClearsHidingFilter(t *testing.T) {
	m, _ := newModel(t, projA, filterFixtures...)
	press(m, "/", "m", "a", "x", "enter", "a")
	typeText(m, "Brand new")
	press(m, "enter")
	checkView(t, "hidden new thread clears filter", m,
		[]string{"Brand new", "Minor fix"}, []string{"Filter:"})
}

func checkElide(t *testing.T, s string, width int, want string) {
	t.Helper()
	if got := elide(s, width); got != want {
		t.Errorf("elide(%q, %d) = %q, want %q", s, width, got, want)
	}
}

func TestElide(t *testing.T) {
	checkElide(t, "short", 10, "short")
	checkElide(t, "exactly10!", 10, "exactly10!")
	checkElide(t, "eleven char", 10, "eleven ch…")
	checkElide(t, "anything", 1, "…")
	checkElide(t, "anything", 0, "")
	checkElide(t, "wide 🧵 glyph", 7, "wide …")
}

// checkIDShown asserts that, in every theme at the given width, a thread
// with the given title has a row with its id, then the start of its title,
// and then, after the title is elided, its age.
func checkIDShown(t *testing.T, name string, width int, title string) {
	t.Helper()
	for _, theme := range ThemeNames() {
		m, _ := newModel(t, projA, fixture{projA, title, thread.Open})
		th, _ := LookupTheme(theme)
		m.SetTheme(th)
		m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		v := stripANSI(m.View())
		for _, want := range []string{thread.Suffix(m.selected().ID) + "  " + title[:10], "…  0m"} {
			if !strings.Contains(v, want) {
				t.Errorf("%s (%s @%d): view lacks %q:\n%s", name, theme, width, want, v)
			}
		}
	}
}

func TestLongTitleKeepsID(t *testing.T) {
	long := "A thread title " + strings.Repeat("that goes on ", 20)
	checkIDShown(t, "narrow", 60, long)
	checkIDShown(t, "wide", 120, long)
}

// checkBodyAfter seeds one thread titled "Topic", presses keys, and asserts
// the thread's stored body afterward.
func checkBodyAfter(t *testing.T, name string, keys []string, wantBody string) {
	t.Helper()
	m, s := newModel(t, projA, fixture{projA, "Topic", thread.Open})
	press(m, keys...)
	p, err := s.LookupProject(projA)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	ths, _ := s.Threads(p)
	if len(ths) != 1 {
		t.Fatalf("%s: %d threads, want 1", name, len(ths))
	}
	if got := ths[0].Body; got != wantBody {
		t.Errorf("%s: body\n%q\nwant\n%q", name, got, wantBody)
	}
}

func TestComment(t *testing.T) {
	const orig = "Topic\n\nbody of Topic\n"
	const hdr = "\n**2026-09-04 12:00 (human):**\n"

	checkBodyAfter(t, "one line", []string{"c", "a remark", "enter"},
		orig+hdr+"a remark\n")
	checkBodyAfter(t, "ctrl-j and alt-enter make new lines",
		[]string{"c", "one", "ctrl+j", "two", "alt+enter", "three", "enter"},
		orig+hdr+"one\ntwo\nthree\n")
	checkBodyAfter(t, "list keys are just text", []string{"c", "j", "k", "d", "enter"},
		orig+hdr+"jkd\n")
	checkBodyAfter(t, "esc changes nothing", []string{"c", "a remark", "esc"}, orig)
	checkBodyAfter(t, "blank enter changes nothing", []string{"c", "  ", "enter"}, orig)
	checkBodyAfter(t, "esc keeps a draft", []string{"c", "kept", "esc", "c", " more", "enter"},
		orig+hdr+"kept more\n")
	checkBodyAfter(t, "a saved comment leaves no draft",
		[]string{"c", "first", "enter", "c", "second", "enter"},
		orig+hdr+"first\n"+hdr+"second\n")
}

func TestCommentBox(t *testing.T) {
	m, _ := newModel(t, projA, fixture{projA, "Topic", thread.Open})
	press(m, "c")
	checkView(t, "box open", m, []string{"comment on ", "enter: save"}, []string{"c: comment"})
	press(m, "draft text", "esc")
	checkView(t, "draft kept", m, []string{"comment kept as a draft", "c: comment"}, []string{"draft text"})
	press(m, "c")
	checkView(t, "draft restored", m, []string{"draft text"}, nil)
}

// setBody replaces the body (after the title line) of the thread with
// the given title, and reloads m.
func setBody(t *testing.T, m *Model, s *store.Store, project, title, body string) {
	t.Helper()
	p, err := s.LookupProject(project)
	if err != nil {
		t.Fatal(err)
	}
	ths, _ := s.Threads(p)
	for _, th := range ths {
		if th.Title() == title {
			th.Body = title + "\n\n" + body
			if err := s.Save(p, th); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := m.loadThreads(); err != nil {
		t.Fatal(err)
	}
	m.Update(tickMsg{}) // let syncDetail see the new body
}

// longBody is a body with numbered lines, more than fit in the detail pane.
func longBody() string {
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "line%02d\n\n", i)
	}
	return b.String()
}

func downs(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = "down"
	}
	return keys
}

// checkReader seeds two threads, "First" with a long body and "Second",
// sizes the terminal to width, presses keys, and checks the view.
func checkReader(t *testing.T, name string, width int, keys []string, wantAll, wantNone []string) {
	t.Helper()
	m, s := newModel(t, projA,
		fixture{projA, "First", thread.Open},
		fixture{projA, "Second", thread.Open},
	)
	setBody(t, m, s, projA, "First", longBody())
	m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	press(m, keys...)
	checkView(t, name, m, wantAll, wantNone)
}

func TestReader(t *testing.T) {
	for _, w := range []int{60, 120} {
		at := func(name string) string { return fmt.Sprintf("%s @%d", name, w) }
		checkReader(t, at("list only"), w, nil,
			[]string{"First", "Second", "enter: read"}, []string{"esc: back"})
		checkReader(t, at("down moves the list"), w, []string{"down", "enter"},
			[]string{"body of Second"}, nil)
		checkReader(t, at("enter opens the reader"), w, []string{"enter"},
			[]string{"First", "line01", "esc: back"}, []string{"Second", "enter: read"})
		checkReader(t, at("right opens the reader"), w, []string{"right"},
			[]string{"line01"}, []string{"Second"})
		checkReader(t, at("down scrolls"), w, append([]string{"enter"}, downs(12)...),
			[]string{"line07", "First"}, []string{"line01"})
		checkReader(t, at("end goes to the bottom"), w, []string{"enter", "end"},
			[]string{"line60", "First", "100%"}, []string{"line01"})
		checkReader(t, at("home goes back to the top"), w, []string{"enter", "end", "home"},
			[]string{"line01"}, []string{"line60"})
		checkReader(t, at("space pages"), w, []string{"enter", " "},
			nil, []string{"line01"})
		checkReader(t, at("j changes thread"), w, []string{"enter", "end", "j"},
			[]string{"body of Second"}, []string{"line60"})
		checkReader(t, at("and back starts at the top"), w, []string{"enter", "end", "j", "k"},
			[]string{"line01"}, []string{"line60"})
		checkReader(t, at("esc closes the reader"), w, []string{"enter", "esc"},
			[]string{"First", "Second", "enter: read"}, []string{"esc: back"})
		checkReader(t, at("left closes the reader"), w, []string{"enter", "left"},
			[]string{"First", "Second", "enter: read"}, []string{"esc: back"})
		checkReader(t, at("closing returns to the list"), w, []string{"enter", "x"},
			[]string{"Second", "enter: read"}, []string{"esc: back"})
	}
}

func TestReaderMarkdown(t *testing.T) {
	m, s := newModel(t, projA, fixture{projA, "Topic", thread.Open})
	setBody(t, m, s, projA, "Topic",
		"Some **bold** text and `code`.\n\n"+
			"- an item\n- another\n\n"+
			"**2026-11-08 14:05 (human):**\nA comment.\n\n"+
			"**2026-11-08 15:00 (agent):**\nAnother.\n")
	press(m, "enter")
	checkView(t, "rendered", m,
		[]string{"Some bold text and code.", "• an item", "• another",
			"── 2026-11-08 14:05 · human ──", "A comment.",
			"── 2026-11-08 15:00 · agent ──", "Another."},
		[]string{"**", "`", "(human):"})
}

func checkAgo(t *testing.T, d time.Duration, want string) {
	t.Helper()
	if got := ago(d); got != want {
		t.Errorf("ago(%v) = %q, want %q", d, got, want)
	}
}

func TestAgo(t *testing.T) {
	day := 24 * time.Hour
	checkAgo(t, -time.Minute, "0m")
	checkAgo(t, 59*time.Minute, "59m")
	checkAgo(t, 47*time.Hour, "47h")
	checkAgo(t, 2*day, "2d")
	checkAgo(t, 59*day, "59d")
	checkAgo(t, 60*day, "2mo")
	checkAgo(t, 700*day, "23mo")
	checkAgo(t, 800*day, "2y")
}

// checkExpansion seeds one thread titled "Topic" with the given body,
// at a width of 60, and checks the lines shown below its row.
func checkExpansion(t *testing.T, name, body string, want []string) {
	t.Helper()
	// Comment headers are in local time; pin it so ages come out the same
	// everywhere.
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = time.UTC
	m, s := newModel(t, projA, fixture{projA, "Topic", thread.Open})
	setBody(t, m, s, projA, "Topic", body)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	got := m.expansion(m.selected())
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s: expansion\n%q\nwant\n%q", name, got, want)
	}
}

func TestExpansion(t *testing.T) {
	checkExpansion(t, "no body", "", []string{"created 2026-09-04"})
	checkExpansion(t, "short body", "Just this.\n", []string{"created 2026-09-04", "Just this."})
	checkExpansion(t, "markup dropped, lines joined", "Some **bold** and `code`,\n- and a list\n",
		[]string{"created 2026-09-04", "Some bold and code, and a list"})
	checkExpansion(t, "long body elided",
		strings.Repeat("word ", 40),
		[]string{"created 2026-09-04",
			"word word word word word word word word word",
			"word word word word word word word word word …"})
	checkExpansion(t, "comments counted, not previewed",
		"The body.\n\n**2026-09-01 10:00 (human):**\nA comment.\n\n**2026-09-02 12:00 (agent):**\nAnother.\n",
		[]string{"created 2026-09-04 · 2 comments, last 2d ago", "The body."})
}

func TestListScrollsToSelection(t *testing.T) {
	var fs []fixture
	for i := 1; i <= 20; i++ {
		fs = append(fs, fixture{projA, fmt.Sprintf("Thread %02d", i), thread.Open})
	}
	m, _ := newModel(t, projA, fs...)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 12})
	checkView(t, "top", m, []string{"Thread 01", "body of Thread 01"}, []string{"Thread 12"})
	press(m, downs(15)...)
	checkView(t, "scrolled", m, []string{"Thread 16", "body of Thread 16"}, []string{"Thread 01"})
	press(m, "G")
	checkView(t, "bottom", m, []string{"Thread 20", "body of Thread 20"}, []string{"Thread 05"})
	press(m, "g")
	checkView(t, "back to top", m, []string{"Thread 01", "body of Thread 01"}, []string{"Thread 20"})
}

// checkCopy seeds two threads, presses keys, and checks what was copied
// (the index of the thread whose id it should be, or -1 for nothing) and
// that the view shows wantView.
func checkCopy(t *testing.T, name string, keys []string, want int, wantView string) {
	t.Helper()
	m, s := newModel(t, projA, fixture{projA, "One", thread.Open}, fixture{projA, "Two", thread.Open})
	var copied []string
	m.copy = func(s string) error { copied = append(copied, s); return nil }
	press(m, keys...)
	p, _ := s.LookupProject(projA)
	ths, _ := s.Threads(p)
	var wantCopied []string
	if want >= 0 {
		wantCopied = []string{ths[want].ID}
	}
	if fmt.Sprint(copied) != fmt.Sprint(wantCopied) {
		t.Errorf("%s: copied %q, want %q", name, copied, wantCopied)
	}
	checkView(t, name, m, []string{wantView}, nil)
}

func TestCopyID(t *testing.T) {
	checkCopy(t, "from the list", []string{"y"}, 0, "copied 2026-09-04-")
	checkCopy(t, "after moving", []string{"j", "y"}, 1, "copied 2026-09-05-")
	checkCopy(t, "from the reader", []string{"j", "enter", "y"}, 1, "copied 2026-09-05-")
	checkCopy(t, "y in a comment is text", []string{"c", "y"}, -1, "comment on")
}

func TestRename(t *testing.T) {
	const orig = "Topic\n\nbody of Topic\n"
	checkBodyAfter(t, "appended to", []string{"R", ": more", "enter"}, "Topic: more\n\nbody of Topic\n")
	checkBodyAfter(t, "replaced", append(append([]string{"R"}, backspaces(5)...), "area: new", "enter"),
		"area: new\n\nbody of Topic\n")
	checkBodyAfter(t, "esc changes nothing", []string{"R", "xyz", "esc"}, orig)
	checkBodyAfter(t, "blank changes nothing", append(append([]string{"R"}, backspaces(5)...), "enter"), orig)
	checkBodyAfter(t, "from the reader", []string{"enter", "R", "!", "enter"}, "Topic!\n\nbody of Topic\n")
	checkBodyAfter(t, "list keys are just text", []string{"R", "jkdx", "enter"}, "Topicjkdx\n\nbody of Topic\n")
}

func backspaces(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = "backspace"
	}
	return keys
}

func checkWrap(t *testing.T, name, s string, width int, want ...string) {
	t.Helper()
	if got := wrapRendered(s, width); got != strings.Join(want, "\n") {
		t.Errorf("%s: wrapped to %d\n%s\nwant\n%s", name, width, got, strings.Join(want, "\n"))
	}
}

func TestWrapRendered(t *testing.T) {
	checkWrap(t, "short lines alone", "one\n\ntwo", 10, "one", "", "two")
	checkWrap(t, "breaks at spaces, not hyphens", "run lt list -scope all now", 16,
		"run lt list", "-scope all now")
	checkWrap(t, "trailing padding ignored", "fits     ", 4, "fits")
	checkWrap(t, "bullet hangs", "• an item that wraps", 12, "• an item", "  that wraps")
	checkWrap(t, "nested bullet hangs", "  • an item that wraps", 14, "  • an item", "    that wraps")
	checkWrap(t, "numbered item hangs", "1. an item that wraps", 13, "1. an item", "   that wraps")
	checkWrap(t, "quote bar repeats", "│ quoted words here", 10, "│ quoted", "│ words", "│ here")
	checkWrap(t, "long word cut", "a abcdefghij b", 4, "a", "abcd", "efgh", "ij b")
	checkWrap(t, "styling kept", "\x1b[1mbold words\x1b[0m here", 10,
		"\x1b[1mbold words\x1b[0m", "here")
}

// The body that showed the old wrapping's faults: one paragraph, with
// options like "-scope" and "-project" in it.
const optionsBody = "A project in the local collection never syncs, so once abandoned it lingers in the cache forever: it shows in the browser's project picker and 'lt list -scope all', and unlike the old Markdown store there is no directory to rm. Idea: a command like 'lt drop-project -project ID' that deletes a local project and its threads, limited to local at first (in a synced collection, deleting destroys it for every machine and client, a much larger blast radius), and requiring an explicit -project ID since a path-identified project's directory is likely gone.\n"

func TestReaderWrapsWithinWidth(t *testing.T) {
	m, _ := newModel(t, projA)
	for w := 40; w <= 200; w++ {
		lines := strings.Split(stripANSI(m.renderBody(optionsBody, w)), "\n")
		words := 0
		for _, l := range lines {
			if lipgloss.Width(l) > w {
				t.Errorf("@%d: line is %d wide: %q", w, lipgloss.Width(l), l)
			}
			if strings.HasSuffix(l, " -") || strings.HasPrefix(l, "scope") {
				t.Errorf("@%d: an option is split: %q", w, l)
			}
			words += len(strings.Fields(l))
		}
		if want := len(strings.Fields(optionsBody)); words != want {
			t.Errorf("@%d: %d words, want %d", w, words, want)
		}
	}
}

// checkSplit splits md and checks the parts, each written as its text,
// prefixed with "T:" for a table.
func checkSplit(t *testing.T, name, md string, want ...string) {
	t.Helper()
	var got []string
	for _, p := range splitTables(md) {
		if p.table {
			got = append(got, "T:"+p.text)
		} else {
			got = append(got, p.text)
		}
	}
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Errorf("%s: parts\n%q\nwant\n%q", name, got, want)
	}
}

func TestSplitTables(t *testing.T) {
	const table = "| a | b |\n|---|---|\n| 1 | 2 |\n"
	checkSplit(t, "no table", "Just prose.\n", "Just prose.\n")
	checkSplit(t, "between prose", "Before.\n\n"+table+"\nAfter.\n",
		"Before.\n\n", "T:"+table, "\nAfter.\n")
	checkSplit(t, "at the end, no newline", "Before.\n\n"+strings.TrimSuffix(table, "\n"),
		"Before.\n\n", "T:"+strings.TrimSuffix(table, "\n"), "")
	checkSplit(t, "two tables", table+"\n"+table,
		"", "T:"+table, "\n", "T:"+table, "")
	checkSplit(t, "in a code block, not a table", "```\n"+table+"```\n", "```\n"+table+"```\n")
}

func TestWideTableStaysWhole(t *testing.T) {
	m, _ := newModel(t, projA)
	md := "A paragraph first.\n\n| name | what it does |\n|---|---|\n" +
		"| sync | pulls and pushes every collection the config names, in one request each |\n" +
		"| rehome | moves threads |\n"
	out := stripANSI(m.renderBody(md, 50))
	for _, l := range strings.Split(out, "\n") {
		if lipgloss.Width(l) > 50 {
			t.Errorf("line is %d wide: %q", lipgloss.Width(l), l)
		}
		if strings.Contains(l, "─") && strings.Trim(l, "─┼ ") != "" {
			t.Errorf("rule line holds more than the rule: %q", l)
		}
	}
	if !strings.Contains(out, "A paragraph first.\n\n name ") {
		t.Errorf("table is not one blank line below the prose:\n%s", out)
	}
	for _, want := range []string{"A paragraph first.", " sync ", " rehome │ moves threads"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered table lacks %q:\n%s", want, out)
		}
	}
}

func TestTextWidthCapped(t *testing.T) {
	m, _ := newModel(t, projA)
	md := optionsBody + "\n| name | what it does |\n|---|---|\n| sync | " +
		strings.Repeat("pulls and pushes ", 8) + "|\n\n" +
		"**2026-11-08 14:05 (human):**\nA comment.\n"
	widest, widestTable := 0, 0
	for _, l := range strings.Split(stripANSI(m.renderBody(md, 200)), "\n") {
		if strings.ContainsAny(l, "│┼") {
			widestTable = max(widestTable, lipgloss.Width(l))
		} else {
			widest = max(widest, lipgloss.Width(l))
		}
	}
	if widest > maxTextWidth || widest < maxTextWidth-10 {
		t.Errorf("prose and dividers are %d wide at most, want just under %d", widest, maxTextWidth)
	}
	if widestTable <= maxTextWidth {
		t.Errorf("table is %d wide at most, want it wider than %d", widestTable, maxTextWidth)
	}
}

func checkCreatedBy(t *testing.T, origin thread.Origin, want string) {
	t.Helper()
	th := &thread.Thread{Created: now.Local(), Origin: origin}
	if got := createdBy(th, "2006-01-02"); got != want {
		t.Errorf("createdBy with origin %q = %q, want %q", origin, got, want)
	}
}

func TestCreatedBy(t *testing.T) {
	day := now.Local().Format("2006-01-02")
	checkCreatedBy(t, thread.OriginAgent, "created "+day+" by agent")
	checkCreatedBy(t, thread.OriginHuman, "created "+day+" by human")
	checkCreatedBy(t, "", "created "+day)
}

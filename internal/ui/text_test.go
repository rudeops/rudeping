package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
)

var testNow = time.Date(2026, 10, 25, 11, 42, 0, 0, time.UTC)

func demoCore() *core { return newCore(Options{Interval: time.Second, Demo: true}, testNow) }

func inLang(t *testing.T, lang string) {
	t.Helper()
	prev := i18n.T
	if err := i18n.Set(lang); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.T = prev })
}

func TestTextViewFitsWindow(t *testing.T) {
	failing := demoCore()
	failing.stats.Add(probe.Result{Seq: 151, Err: context.DeadlineExceeded, Total: 10 * time.Second})
	empty := newCore(Options{Target: "https://" + strings.Repeat("très-long-sous-domaine.", 8) + "example.com/", Interval: time.Second, Insecure: true}, testNow)
	empty.probing, empty.probeAt = true, testNow.Add(-3*time.Second)
	for _, lang := range []string{"fr", "en"} {
		inLang(t, lang)
		for name, c := range map[string]*core{"démo": demoCore(), "échec": failing, "vide": empty} {
			for _, cols := range []int{1, 10, 30, 49, 50, 51, 52, 60, 63, 64, 71, 72, 79, 80, 89, 90, 100, 124, 160, 300} {
				for _, rows := range []int{1, 5, 8, 10, 12, 15, 18, 20, 24, 30, 40, 60, 100} {
					view := model{core: c, width: cols, height: rows}.View()
					lines := strings.Split(view, "\n")
					if len(lines) > rows {
						t.Errorf("%s %s %dx%d : %d lignes", lang, name, cols, rows, len(lines))
					}
					for _, l := range lines {
						if w := lipgloss.Width(l); w > cols {
							t.Errorf("%s %s %dx%d : ligne de %d colonnes", lang, name, cols, rows, w)
							break
						}
					}
				}
			}
		}
	}
}

func TestTextViewKeepsEssentials(t *testing.T) {
	inLang(t, "fr")
	c := demoCore()
	for _, size := range [][2]int{{80, 24}, {60, 20}, {52, 16}} {
		view := model{core: c, width: size[0], height: size[1]}.View()
		for _, want := range []string{"rudeping", "TEMPS DE RÉPONSE", "DISPONIBILITÉ", "HISTORIQUE", "200 OK"} {
			if !strings.Contains(view, want) {
				t.Errorf("%dx%d : %q absent", size[0], size[1], want)
			}
		}
	}
}

func TestTextViewShowsChangedHeaders(t *testing.T) {
	inLang(t, "fr")
	c := demoCore()
	view := model{core: c, width: 90, height: 70}.View()
	for _, want := range []string{"EN-TÊTES · 17", "x-served-by", "cache-cdg20741-CDG", yellowStyle.Render(c.stats.Recent[len(c.stats.Recent)-1].Header.Get("Age"))} {
		if !strings.Contains(view, want) {
			t.Errorf("%q absent", want)
		}
	}
}

func TestTextViewWideColumns(t *testing.T) {
	inLang(t, "fr")
	view := model{core: demoCore(), width: 124, height: 40}.View()
	for _, want := range []string{"TEMPS DE RÉPONSE", "DISPONIBILITÉ", "ÉTAPES · DERNIÈRE SONDE", "HISTORIQUE · 70 SONDES", "RÉPONSE", "TLS", "ÉVÉNEMENTS", "EN-TÊTES · 17", "propulsé par"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q absent", want)
		}
	}
	for _, l := range strings.Split(view, "\n") {
		if r := []rune(l); strings.Contains(l, "ÉTAPES · DERNIÈRE SONDE") && strings.TrimSpace(string(r[min(len(r), 80):])) == "" {
			t.Errorf("rien à droite des étapes : %q", l)
		}
	}
}

func TestTextViewShowsOutage(t *testing.T) {
	inLang(t, "fr")
	c := demoCore()
	for i := range 3 {
		c.stats.Add(probe.Result{Seq: 151 + i, At: testNow.Add(time.Duration(i-3) * time.Second), Err: context.DeadlineExceeded, Total: time.Second})
	}
	for _, size := range [][2]int{{124, 40}, {80, 24}, {52, 16}} {
		view := model{core: c, width: size[0], height: size[1]}.View()
		for _, want := range []string{"EN PANNE", "délai dépassé", "depuis 3 s · 3 échecs"} {
			if !strings.Contains(view, want) {
				t.Errorf("%dx%d : %q absent", size[0], size[1], want)
			}
		}
	}
	c.stats.Add(probe.Result{Seq: 154, At: testNow, Status: 200, Total: 100 * time.Millisecond})
	if view := (model{core: c, width: 124, height: 40}).View(); strings.Contains(view, "EN PANNE") {
		t.Error("« EN PANNE » encore affiché après le rétablissement")
	}
}

func TestAllocate(t *testing.T) {
	for _, tc := range []struct {
		values []float64
		w      int
	}{
		{[]float64{1, 15, 35, 71, 5}, 100},
		{[]float64{0.1, 0.1, 0.1, 500, 0.1}, 20},
		{[]float64{1, 1}, 2},
	} {
		got := allocate(tc.values, tc.w)
		sum := 0
		for _, n := range got {
			if n < 1 {
				t.Errorf("%v : segment vide %v", tc.values, got)
			}
			sum += n
		}
		if sum != tc.w {
			t.Errorf("%v sur %d : total %d (%v)", tc.values, tc.w, sum, got)
		}
	}
}

func TestFormats(t *testing.T) {
	inLang(t, "fr")
	for _, tc := range []struct{ got, want string }{
		{formatMs(2400 * time.Microsecond), "2,4"},
		{formatMs(142400 * time.Microsecond), "142"},
		{formatSeconds(time.Second), "1 s"},
		{formatSeconds(1500 * time.Millisecond), "1,5 s"},
		{formatSeconds(10 * time.Second), "10 s"},
		{formatBytes(512), "512 o"},
		{formatBytes(14862), "14,9 ko"},
		{formatBytes(148620), "149 ko"},
		{formatBytes(2_400_000), "2,4 Mo"},
		{formatSpan(63*24*time.Hour + time.Hour), "63 j"},
		{formatSpan(5 * time.Hour), "5 h"},
	} {
		if tc.got != tc.want {
			t.Errorf("%q, attendu %q", tc.got, tc.want)
		}
	}
}

func TestCountStopsProbing(t *testing.T) {
	inLang(t, "fr")
	c := newCore(Options{Interval: time.Second, Demo: true, Count: demoBacklog}, testNow)
	m := model{core: c, width: 124, height: 40}
	if cmd := m.begin(); cmd != nil || c.probing {
		t.Error("une sonde part après la dernière demandée")
	}
	if view := m.View(); !strings.Contains(view, "terminé") {
		t.Error("« terminé » absent de l'en-tête")
	}
	if s := c.summary(testNow); !strings.Contains(s, "150 sondes envoyées, 147 réussies, 2 % d'échecs") {
		t.Errorf("résumé : %q", s)
	}
}

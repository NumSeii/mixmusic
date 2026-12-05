package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestKineticPrefix(t *testing.T) {
	words := []lyrics.Word{{Text: "Olá", StartMs: 1000}, {Text: "mun", StartMs: 1500}, {Text: "do", StartMs: 2000}}
	for _, tc := range []struct {
		at   int
		want string
	}{
		{999, ""}, {1000, "Olá"}, {1500, "Olá, mun"}, {2000, "Olá, mundo!"},
	} {
		if got := kineticPrefix("Olá, mundo!", words, time.Duration(tc.at)*time.Millisecond); got != tc.want {
			t.Errorf("at %d ms: got %q, want %q", tc.at, got, tc.want)
		}
	}
	if got := kineticPrefix("line only", nil, 0); got != "line only" {
		t.Errorf("untimed words: %q", got)
	}
	if got := kineticPrefix("other", []lyrics.Word{{Text: "missing"}}, 0); got != "other" {
		t.Errorf("unmatched word: %q", got)
	}
	overlap := []lyrics.Word{{Text: "one", StartMs: 0}, {Text: "two", StartMs: 2000}, {Text: "three", StartMs: 500}}
	if got := kineticPrefix("one two three", overlap, time.Second); got != "one two three" {
		t.Errorf("overlapping voices: %q", got)
	}
}

func TestKineticStageShowsOnlyTheSungWords(t *testing.T) {
	s, tt := stageOn(t, stageSong, 15200*time.Millisecond, false)
	s.set.LyricsStyle = settings.LyricStyleKinetic
	s.drain()
	tt.Frame()
	if _, ok := tt.Find("WIND"); !ok {
		t.Fatalf("the sung words are missing: %q", tt.Texts())
	}
	if _, ok := tt.Find("Quiet as the harbour light"); ok {
		t.Error("the previous line is visible")
	}
}

func TestKineticLine(t *testing.T) {
	lines := []lyrics.Line{{TimeMs: 1000}, {TimeMs: 2000}, {TimeMs: 2000}, {TimeMs: 4000}}
	for _, tc := range []struct{ ms, want int }{{0, -1}, {1000, 0}, {2000, 2}, {3999, 2}, {4000, 3}, {1500, 0}} {
		if got := kineticLine(lines, time.Duration(tc.ms)*time.Millisecond); got != tc.want {
			t.Errorf("at %d ms: got %d, want %d", tc.ms, got, tc.want)
		}
	}
}

func TestKineticColorAlternatesAcrossLines(t *testing.T) {
	ly := lyrics.Lyrics{Lines: []lyrics.Line{
		{Text: "one two", Words: []lyrics.Word{word("one", 0, 300), word("two", 500, 800)}},
		{Text: "three four", Words: []lyrics.Word{word("three", 1000, 1300), word("four", 1500, 1800)}},
	}}
	x := lyricsExtra{}
	for _, tc := range []struct{ line, chunk, want int }{{0, 0, 0}, {0, 1, 1}, {1, 0, 2}, {1, 1, 3}} {
		if got := kineticColorIndex(ly, x, tc.line, tc.chunk, true); got != tc.want {
			t.Errorf("line %d chunk %d: %d, want %d", tc.line, tc.chunk, got, tc.want)
		}
	}
	if got := kineticColorIndex(ly, x, 1, 0, false); got != 1 {
		t.Errorf("before the next word: color %d, want 1", got)
	}
	black, white := kineticColors(0, false)
	other, otherInk := kineticColors(1, false)
	if black == other || white == otherInk {
		t.Fatal("the colors did not invert")
	}
	still, _ := kineticColors(1, true)
	if still != black {
		t.Fatal("reduced motion should keep a stable background")
	}
}

func TestKineticChunksRespectWordsAndSyllables(t *testing.T) {
	text := "One beautiful day, we go home!"
	words := []lyrics.Word{
		word("One", 1000, 1200), word("beau", 1300, 1400), word("tiful", 1400, 1600),
		word("day", 1700, 1900), word("we", 2000, 2200), word("go", 2300, 2500), word("home", 2600, 2800),
	}
	for _, tc := range []struct {
		at    int
		want  string
		chunk int
	}{
		{999, "", 0}, {1300, "beautiful", 1}, {1400, "beautiful", 1}, {1700, "day,", 2},
		{2000, "we", 3}, {2300, "go", 4}, {2600, "home!", 5},
		{1700, "day,", 2},
	} {
		got, chunk, _ := kineticChunk(text, words, ms(tc.at))
		if got != tc.want || chunk != tc.chunk {
			t.Errorf("at %d: %q chunk %d, want %q chunk %d", tc.at, got, chunk, tc.want, tc.chunk)
		}
	}
	if got, _, _ := kineticChunk("a b c", []lyrics.Word{word("a", 0, 500), word("b", 900, 1000), word("c", 200, 400)}, ms(500)); got != "a b c" {
		t.Errorf("overlap: %q", got)
	}
	if got, chunk, _ := kineticChunk("Hoje é lindo", []lyrics.Word{word("Hoje", 1000, 1100), word("é", 1120, 1180), word("lindo", 1500, 1900)}, ms(1120)); got != "Hoje é" || chunk != 0 {
		t.Errorf("fast group %d: %q", chunk, got)
	}
	characters := []lyrics.Word{word("今", 0, 100), word("日", 100, 200), word("は", 200, 300), word("晴", 300, 400), word("れ", 400, 500)}
	if got, chunk, _ := kineticChunk("今日は晴れ", characters, ms(400)); got != "れ" || chunk != 1 {
		t.Errorf("CJK chunk %d: %q", chunk, got)
	}
	if got, chunk, _ := kineticChunk("사랑", []lyrics.Word{word("사", 1000, 1400), word("랑", 1400, 1800)}, ms(1000)); got != "사랑" || chunk != 0 {
		t.Errorf("Korean word %d: %q", chunk, got)
	}
}

func TestKineticGapUsesWordEnds(t *testing.T) {
	line := lyrics.Line{Words: []lyrics.Word{word("long", 1000, 5000)}}
	next := lyrics.Line{TimeMs: 9000}
	if _, ok := kineticGap(line, next, ms(4000)); ok {
		t.Fatal("sustained word treated as silence")
	}
	if p, ok := kineticGap(line, next, ms(7000)); !ok || p != 0.5 {
		t.Fatalf("gap progress = %v, %v", p, ok)
	}
	if _, ok := kineticGap(line, next, ms(9000)); ok {
		t.Fatal("gap extends past the next line")
	}
	if _, ok := kineticGap(lyrics.Line{}, next, ms(7000)); ok {
		t.Fatal("invented a gap without word timing")
	}
}

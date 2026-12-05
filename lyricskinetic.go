package main

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/lyrics"
)

// kineticPrefix preserves the original spacing and punctuation, including
// syllables which are timed separately. Unmatched timings fall back to the
// complete line rather than displaying a misleading fragment.
func kineticPrefix(text string, words []lyrics.Word, at time.Duration) string {
	if len(words) == 0 {
		return text
	}
	// Overlapping voices can be listed in text order with earlier timestamps
	// later in the line. A prefix cannot represent them without hiding a voice.
	for i := 1; i < len(words); i++ {
		if words[i].StartMs < words[i-1].StartMs {
			return text
		}
	}
	end, shown := 0, 0
	for _, word := range words {
		if word.Text == "" {
			continue
		}
		i := strings.Index(text[end:], word.Text)
		if i < 0 {
			return text
		}
		end += i + len(word.Text)
		if ms(word.StartMs) > at {
			break
		}
		shown = end
	}
	if shown == end && end == len(text) {
		return text
	}
	if shown > 0 && shown == end {
		return text
	}
	return text[:shown]
}

// kineticChunk splits only at word boundaries, keeping timed syllables
// together. Each chunk appears as its own words begin, preserving punctuation.
func kineticChunk(text string, words []lyrics.Word, at time.Duration) (string, int, time.Duration) {
	if len(words) == 0 {
		return text, 0, 0
	}
	type span struct {
		start, end int
		word       lyrics.Word
	}
	spans := make([]span, 0, len(words))
	end := 0
	for _, word := range words {
		if word.Text == "" {
			continue
		}
		if len(spans) > 0 && word.StartMs < spans[len(spans)-1].word.StartMs {
			return text, 0, 0
		}
		idx := strings.Index(text[end:], word.Text)
		if idx < 0 {
			return text, 0, 0
		}
		start := end + idx
		end = start + len(word.Text)
		spans = append(spans, span{start, end, word})
	}
	if len(spans) == 0 {
		return text, 0, 0
	}
	type unit struct{ start, end, startMs int }
	units := make([]unit, 0, len(spans))
	for i, s := range spans {
		newWord := i == 0
		if i > 0 {
			between := text[spans[i-1].end:s.start]
			newWord = strings.IndexFunc(between, unicode.IsSpace) >= 0
			if !newWord && between == "" {
				previous, _ := utf8.DecodeLastRuneInString(spans[i-1].word.Text)
				current, _ := utf8.DecodeRuneInString(s.word.Text)
				cjk := func(r rune) bool {
					return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
				}
				newWord = cjk(previous) && cjk(current)
			}
		}
		if newWord {
			start := s.start
			if len(units) == 0 {
				start = 0
			}
			units = append(units, unit{start: start, end: s.end, startMs: s.word.StartMs})
		} else {
			units[len(units)-1].end = s.end
		}
	}
	for i := range units {
		end := len(text)
		if i+1 < len(units) {
			end = units[i+1].start
		}
		units[i].end = end
	}
	chunkStart, chunkNo, chunkTime, count := 0, 0, units[0].startMs, 0
	visible := 0
	for i, u := range units {
		if ms(u.startMs) > at {
			break
		}
		if i > 0 && (u.startMs-units[i-1].startMs > 180 || u.startMs-chunkTime > 300 || count >= 4) {
			chunkStart, chunkNo, chunkTime, count = u.start, chunkNo+1, u.startMs, 0
		}
		count++
		visible = u.end
	}
	if visible < chunkStart {
		return "", chunkNo, ms(chunkTime)
	}
	return strings.TrimSpace(text[chunkStart:visible]), chunkNo, ms(chunkTime)
}

// kineticGap is known only when the provider gives the end of the final word.
func kineticGap(line lyrics.Line, next lyrics.Line, at time.Duration) (float32, bool) {
	if len(line.Words) == 0 {
		return 0, false
	}
	last := line.Words[0]
	for _, w := range line.Words[1:] {
		if w.EndMs > last.EndMs {
			last = w
		}
	}
	if last.EndMs <= last.StartMs {
		return 0, false
	}
	begin, end := ms(last.EndMs), ms(next.TimeMs)
	if end-begin < 600*time.Millisecond || at < begin || at >= end {
		return 0, false
	}
	return float32(at-begin) / float32(end-begin), true
}

// kineticInterlude keeps a restrained moving mark on screen through a known
// instrumental gap. Its phase is deterministic, including after seeking.
func kineticInterlude(c *ui.Context, w, h float32, ink ui.Color, progress float32, at time.Duration, variant int) {
	ui.Box(c).Absolute().Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		fade := float32(math.Sin(math.Pi*float64(progress))) * 0.28
		for i := range 3 {
			phase := float64(at%(2800*time.Millisecond))/float64(2800*time.Millisecond)*2*math.Pi + float64(i)*1.7
			x := r.X + r.W/2 + float32(math.Sin(phase))*min(w*0.12, 90)
			y := r.Y + h*0.73 + float32(i-1)*7
			length := min(w*0.08, 45) * (0.55 + 0.45*float32(math.Cos(phase)*math.Cos(phase)))
			if variant%3 == 1 {
				x = r.X + r.W/2
				length *= 0.6 + 0.4*float32(1+math.Sin(phase))
			}
			if variant%3 == 2 {
				x += float32((int(at/(400*time.Millisecond))+i*3)%5-2) * 4
			}
			p.Fill(ui.Rect{X: x - length/2, Y: y, W: length, H: 2}, ink.Alpha(fade), 1)
		}
	})
}

func kineticLine(lines []lyrics.Line, at time.Duration) int {
	active := -1
	for i, line := range lines {
		if ms(line.TimeMs) > at {
			break
		}
		active = i
	}
	return active
}

func kineticColors(line int, still bool) (ui.Color, ui.Color) {
	black, white := (ui.Color{A: 255}), stageInk
	if line >= 0 && line%2 == 1 && !still {
		return white, black
	}
	return black, white
}

// kineticColorIndex counts displayed groups across lines so the next line
// continues the alternation even when the previous line has several groups.
func kineticColorIndex(ly lyrics.Lyrics, x lyricsExtra, active, chunk int, started bool) int {
	if active < 0 {
		return -1
	}
	index := chunk
	for i := 0; i < active; i++ {
		line := ly.Lines[i]
		text, roman, _ := x.line(i, line.Text)
		if strings.TrimSpace(text) == "" {
			continue
		}
		words, _ := x.words(i, line, text, roman)
		_, last, _ := kineticChunk(text, words, time.Duration(1<<63-1))
		index += last + 1
	}
	if !started {
		index--
	}
	return index
}

// kineticText shares the same composition between the stage and its preview.
func kineticText(c *ui.Context, text, roman, meaning string, style lyricStyle, size, w, h float32, ink ui.Color, opacity float32) {
	text = strings.ToUpper(text)
	width := max(w-64, 1)
	fontSize := size
	for fontSize > 8 {
		font := ui.Font{Family: style.family, Size: fontSize, Weight: style.weight, LineHeight: style.leading}
		_, height := ui.ShapeRichTextWith([]ui.Span{{Text: text}}, font, ui.TextShape{Width: width, Direction: c.Direction()}).Size()
		for _, sub := range []struct {
			text  string
			scale float32
		}{{roman, 0.38}, {meaning, 0.35}} {
			if sub.text != "" {
				_, subHeight := ui.ShapeRichTextWith([]ui.Span{{Text: sub.text}}, ui.Font{Size: fontSize * sub.scale}, ui.TextShape{Width: width, Direction: c.Direction()}).Size()
				height += subHeight + 10
			}
		}
		if height <= h*0.7 {
			break
		}
		fontSize *= 0.9
	}
	ui.Column(c).Size(w, h).Padding(0, 32).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Opacity(opacity).Children(func() {
		ui.Text(c, text).Font(style.family).FontWeight(style.weight).FontSize(fontSize).LineHeight(style.leading).TextColor(ink).TextAlign(ui.Center)
		if roman != "" {
			ui.Text(c, roman).FontSize(fontSize * 0.38).TextColor(ink).TextAlign(ui.Center)
		}
		if meaning != "" {
			ui.Text(c, meaning).FontSize(fontSize * 0.35).TextColor(ink).TextAlign(ui.Center)
		}
	})
}

func (s *shell) kineticLyrics(c *ui.Context, ly lyrics.Lyrics, x lyricsExtra, style lyricStyle) {
	w, h := c.Size()
	clock := s.stage.kineticClock.follow(s.st, c.Now())
	at := clock.at(c.Now())
	active := kineticLine(ly.Lines, at)
	var text, roman, meaning string
	var words []lyrics.Word
	var chunk int
	var chunkStart time.Duration
	if active >= 0 {
		line := ly.Lines[active]
		text, roman, meaning = x.line(active, line.Text)
		words, _ = x.words(active, line, text, roman)
		text, chunk, chunkStart = kineticChunk(text, words, at)
	}
	ground, ink := kineticColors(kineticColorIndex(ly, x, active, chunk, strings.TrimSpace(text) != ""), c.Preferences().ReduceMotion)
	s.stage.kineticInk = ink
	if clock.moving {
		c.After(33 * time.Millisecond)
	}
	ui.Box(c.Key("kinetic-lyrics")).Size(w, h).Background(ground).Children(func() {
		if active >= 0 {
			line := ly.Lines[active]
			opacity := float32(1)
			if !c.Preferences().ReduceMotion && len(words) > 0 && chunkStart > 0 && at >= chunkStart {
				opacity = min(1, float32(at-chunkStart)/float32(60*time.Millisecond))
			}
			if !c.Preferences().ReduceMotion && active+1 < len(ly.Lines) {
				if progress, ok := kineticGap(line, ly.Lines[active+1], at); ok {
					opacity *= 1 - progress
					kineticInterlude(c, w, h, ink, progress, at, active)
				}
			}
			kineticText(c, text, roman, meaning, style, s.lk.size(style.size*float32(s.set.LyricsSize)), w, h, ink, opacity)
		}
		ui.RichText(c).Absolute().Bottom(10).Left(16).Right(60).FontSize(s.lk.captionSize()).TextColor(ink.Alpha(0.8)).Children(func() { s.creditParts(c, ly) })
	})
}

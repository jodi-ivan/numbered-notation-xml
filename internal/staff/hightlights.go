package staff

import (
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jodi-ivan/numbered-notation-xml/internal/entity"
	"github.com/jodi-ivan/numbered-notation-xml/internal/lyric"
	"github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"
	"github.com/jodi-ivan/numbered-notation-xml/internal/staff/lines"
	"github.com/jodi-ivan/numbered-notation-xml/utils/canvas"
	"github.com/jodi-ivan/numbered-notation-xml/utils/params"
)

func getTotalChar(note *entity.NoteRenderer) int {
	if len(note.Lyric) == 0 {
		return 0
	}
	whole := entity.LyricVal(note.Lyric[0].Text).String()
	total := utf8.RuneCountInString(whole)

	if unicode.IsDigit(rune(whole[0])) {
		total -= 2
	}

	if note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeEnd || note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeSingle {
		total++
	}
	return total
}

func Highligts(ctx context.Context, notes []*entity.NoteRenderer) {
	param, ok := params.GetParamFromContext(ctx)
	if !ok || param.Hightliter == nil {
		return
	}

	spans := param.Hightliter["1"]
	if len(spans) == 0 {
		return
	}

	if len(notes) == 0 {
		return
	}

	parseInt := func(val string) int {
		res, _ := strconv.ParseInt(val, 10, 64)
		return int(res)
	}

	repeats := params.GetRepeats(ctx)
	if len(repeats) > 0 {

		locs := []string{}
		for _, span := range spans {
			for k, v := range param.HighlighterRepeat {
				if (v[0] >= span[0] && v[1] <= span[1]) || (span[1] >= v[0] && span[1] <= v[1]) {
					// log.Println("============ FOUND IT, lalalala", span, k)
					locs = append(locs, k)
				}
			}
		}

		for _, loc := range locs {
			pos := strings.Split(loc, ":")
			measureNumber, indexNote, lyricIndex := parseInt(pos[0]), parseInt(pos[1]), parseInt(pos[2])-1

			for _, note := range notes {
				if note.MeasureNumber == measureNumber && note.MeasureIndex == indexNote && len(note.Lyric) > 0 {
					note.Lyric[lyricIndex].Highlights = params.Span{0, utf8.RuneCountInString(entity.LyricVal(note.Lyric[lyricIndex].Text).String())}
				}
			}

		}

		return
	}

	noteIndex := 0

	for _, span := range spans {

		start, end := span[0], span[1]

		currentWord := 0

		for noteIndex < len(notes) {
			note := notes[noteIndex]
			noteLength := getTotalChar(note)

			noteStart := param.HightliterCtr
			noteEnd := param.HightliterCtr + noteLength

			// This note is completely before the span.
			if noteEnd <= start {
				param.HightliterCtr = noteEnd
				noteIndex++
				continue
			}

			// This note starts at or after the end of the span.
			// Since spans are ordered, we're done with this span.
			if noteStart >= end {
				break
			}

			// We have an overlap.
			if len(note.Lyric) > 0 {

				endSubSpan := currentWord
				if endSubSpan == 0 {
					endSubSpan += noteLength
				}
				lyricVal := entity.LyricVal(note.Lyric[0].Text).String()
				if unicode.IsDigit(rune(lyricVal[0])) {
					start -= 2
					end -= 2
				}

				note.Lyric[0].Highlights = params.Span{0, end - start - endSubSpan}
				if strings.Contains(lyricVal, "'") && note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeSingle {
					note.Lyric[0].Highlights = params.Span{0, utf8.RuneCountInString(lyricVal)}

				}

				currentWord += noteLength

			}

			// Move to the next note.
			param.HightliterCtr = noteEnd
			noteIndex++
		}
	}
}

func (rsa *renderStaffAlign) ScanForHighlight(notes []*entity.NoteRenderer) map[int][][2]int {
	results := make(map[int][][2]int)

	for _, note := range notes {
		for _, l := range note.Lyric {
			if l.Highlights[0] >= 0 && l.Highlights[1] == 0 {
				continue
			}

			var start, end int

			switch l.Syllabic {
			case musicxml.LyricSyllabicTypeBegin:
				start = note.PositionX
				results[l.Number] = append(results[l.Number], [2]int{start, 0})

			case musicxml.LyricSyllabicTypeEnd:
				end = note.PositionX + int(rsa.Lyric.CalculateLyricWidth(entity.LyricVal(l.Text).String()))
				if len(results[l.Number]) == 0 {
					results[l.Number] = [][2]int{{}}
				}
				lastSpanIdx := len(results[l.Number]) - 1
				lastSpan := (results[l.Number])[lastSpanIdx]
				lastSpan[1] = end - lastSpan[0]
				results[l.Number][lastSpanIdx] = lastSpan
			case musicxml.LyricSyllabicTypeSingle:
				start = note.PositionX
				end = int(rsa.Lyric.CalculateLyricWidth(entity.LyricVal(l.Text).String()))
				results[l.Number] = append(results[l.Number], [2]int{start, end})
			default:
				continue
			}

		}
	}
	return results
}

func (rsa *renderStaffAlign) StaffHighlights(ctx context.Context, canv canvas.Canvas, notes []*entity.NoteRenderer, yPos, leftLayoutMargin, lastPos int, stafflines lines.LineStaff) {
	spans := rsa.ScanForHighlight(notes)
	yOffset := 0
	for lyricNumber, l := range spans {
		yOffset = ((lyricNumber - 1) * lyric.LINE_BETWEEN_LYRIC)

		for _, span := range l {
			start := span[0]
			if start == 0 {
				start = leftLayoutMargin + ((stafflines.GetLeftIndent(ctx, 2) - leftLayoutMargin) / 2)
				span[1] = span[1] - start
			}
			end := span[1]
			if end == 0 {
				end = lastPos - start
			}
			canv.Rect(start-2, yPos+yOffset+10, end+4, 24, `fill="#E3EFEC"`)
		}
	}

}

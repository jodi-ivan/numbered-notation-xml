package staff

import (
	"context"
	"log"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jodi-ivan/numbered-notation-xml/internal/entity"
	"github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"
	"github.com/jodi-ivan/numbered-notation-xml/utils/params"
)

func getTotalChar(note *entity.NoteRenderer) int {
	if len(note.Lyric) == 0 {
		return 0
	}
	whole := entity.LyricVal(note.Lyric[0].Text).String()
	total := len(whole)

	if unicode.IsDigit(rune(whole[0])) {
		total -= 2
	}

	if note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeEnd || note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeSingle {
		total++
	}
	return total
}

func PrintWithSortedKey(collection map[string]params.Span) { // complete this. AI!
	keys := make([]string, 0, len(collection))
	for k := range collection {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		log.Println(k, collection[k])
	}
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

	if len(notes) == 0 || len(notes[0].Lyric) == 0 {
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

		for _, pos := range locs {
			locs := strings.Split(pos, ":")
			measureNumber, indexNote, lyricIndex := parseInt(locs[0]), parseInt(locs[1]), parseInt(locs[2])-1

			for _, note := range notes {
				if note.MeasureNumber == measureNumber && note.MeasureIndex == indexNote && len(note.Lyric) > 0 {
					note.Lyric[lyricIndex].Highlights = params.Span{0, len(entity.LyricVal(note.Lyric[lyricIndex].Text))}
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
					continue
				}

				note.Lyric[0].Highlights = params.Span{0, end - start - endSubSpan}
				if strings.Contains(lyricVal, "'") && note.Lyric[0].Syllabic == musicxml.LyricSyllabicTypeSingle {
					note.Lyric[0].Highlights = params.Span{0, len(lyricVal)}

				}

				currentWord += noteLength

			}

			// Move to the next note.
			param.HightliterCtr = noteEnd
			noteIndex++
		}
	}
}

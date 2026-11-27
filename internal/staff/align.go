package staff

import (
	"context"
	"fmt"
	"math"

	"github.com/jodi-ivan/numbered-notation-xml/internal/barline"
	"github.com/jodi-ivan/numbered-notation-xml/internal/breathpause"
	"github.com/jodi-ivan/numbered-notation-xml/internal/constant"
	"github.com/jodi-ivan/numbered-notation-xml/internal/entity"
	"github.com/jodi-ivan/numbered-notation-xml/internal/gregorian"
	"github.com/jodi-ivan/numbered-notation-xml/internal/keysig"
	"github.com/jodi-ivan/numbered-notation-xml/internal/layout"
	"github.com/jodi-ivan/numbered-notation-xml/internal/lyric"
	"github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"
	"github.com/jodi-ivan/numbered-notation-xml/internal/numbered"
	"github.com/jodi-ivan/numbered-notation-xml/internal/rhythm"
	"github.com/jodi-ivan/numbered-notation-xml/internal/rhythm/splitter"
	"github.com/jodi-ivan/numbered-notation-xml/internal/staff/lines"
	"github.com/jodi-ivan/numbered-notation-xml/internal/staff/text"
	"github.com/jodi-ivan/numbered-notation-xml/internal/staff/toping"
	"github.com/jodi-ivan/numbered-notation-xml/internal/timesig"
	"github.com/jodi-ivan/numbered-notation-xml/utils/canvas"
	"github.com/jodi-ivan/numbered-notation-xml/utils/params"
)

type RenderStaffWithAlign interface {
	RenderWithAlign(ctx context.Context, canv canvas.Canvas, staffPos, y int, ts timesig.TimeSignature, ks keysig.KeySignature, noteRenderer [][]*entity.NoteRenderer) int
}

func NewRenderAlign() RenderStaffWithAlign {

	barlineInteractor := barline.NewBarline()
	lyricInteractor := lyric.NewLyric()
	return &renderStaffAlign{
		Numbered: numbered.New(lyricInteractor, barlineInteractor),
		Rhythm:   rhythm.New(splitter.New()),
		Barline:  barlineInteractor,
		Lyric:    lyricInteractor,
		Text:     text.NewText(lyricInteractor),
		Toping:   toping.NewToping(),

		Gregorian: gregorian.NewGregorian(),
	}
}

type renderStaffAlign struct {
	Barline  barline.Barline
	Numbered numbered.Numbered
	Rhythm   rhythm.Rhythm
	Text     text.Text
	Toping   toping.Toping
	Lyric    lyric.Lyric

	Gregorian gregorian.Gregorian
}

func alignJustify(measure []*entity.NoteRenderer, y int, addedSpace float64, count *int, measureIndex int, lastMeasure bool) {
	dotPositioner := numbered.DotPosition{}

	for i, note := range measure { // measure

		note.PositionY = y

		// do not add left spacing on first note  on the first measure
		if i == 0 && measureIndex == 0 {
			dotPositioner.Reset(note.PositionX)
			continue
		}

		// don't add to the end either
		if lastMeasure && i == len(measure)-1 {
			dotPositioner.Render(note.PositionX)
			continue
		}

		note.PositionX += int(addedSpace * float64(*count))
		*count = *count + 1

		if breathpause.IsBreathMark(note) {
			note.PositionX -= 5
		}
		if note.IsDotted {
			if dotPositioner.Address == nil {
				dotPositioner.Address = []*int{}
			}
			dotPositioner.Address = append(dotPositioner.Address, &note.PositionX)
		} else {
			if len(dotPositioner.Address) > 0 {
				dotPositioner.Render(note.PositionX)
			} else {
				dotPositioner.Reset(note.PositionX)
			}
		}
	}
}

func (rsa *renderStaffAlign) getAddedSpace(layoutWidth, rightIndent int, lastNote *entity.NoteRenderer, rightAlignOffset *int, totalNotes int) (float64, int) {

	remaining := float64((layoutWidth - rightIndent) - lastNote.PositionX)

	lastPos := layoutWidth - rightIndent
	lastNote.PositionX = lastPos - 4
	if lastNote.Barline != nil {
		remaining -= barline.GetBarlineWidth(lastNote.Barline.BarStyle)
	} else if len(lastNote.Lyric) > 0 {
		lyricWidth := int(math.Round(rsa.Lyric.CalculateOverallWidth(lastNote.Lyric)))
		*rightAlignOffset = lyricWidth / 2
		lastNote.PositionX -= lyricWidth
		remaining -= float64(lyricWidth)
	}

	return remaining / float64(totalNotes), lastPos
}

func (rsa *renderStaffAlign) RenderWithAlign(ctx context.Context, canv canvas.Canvas, staffPos, y int, ts timesig.TimeSignature, ks keysig.KeySignature, noteRenderer [][]*entity.NoteRenderer) int {

	if len(noteRenderer) == 0 {
		return 0
	}
	flatten := []*entity.NoteRenderer{}

	count := 1
	slurTiesNote := []*entity.NoteRenderer{}
	rightAlignOffset := 0

	// proprocessing
	totalNotes := 0
	for _, measure := range noteRenderer {
		totalNotes += len(measure)
		flatten = append(flatten, measure...)

		for _, note := range measure {
			if note.Tie != nil || note.Slur != nil {
				slurTiesNote = append(slurTiesNote, note)
			}
		}
	}

	Highligts(ctx, flatten)
	lastMeasure := noteRenderer[len(noteRenderer)-1]
	lastNote := lastMeasure[len(lastMeasure)-1]

	added, lastPos := 0.0, lastNote.PositionX
	leftLayoutMargin, rightLayoutMargin := layout.GetMargin(ctx)

	staffMarginRight := lastPos

	if di := params.GetDeviceInformation(ctx); di != nil && params.IgnoreNewLine(ctx) {
		dDimension, _ := params.GetDeviceDimensions(ctx)
		if dDimension != 0 {
			lastPos = dDimension
			staffMarginRight = lastPos
		}

		added, lastPos = rsa.getAddedSpace(lastPos, rightLayoutMargin, lastNote, &rightAlignOffset, totalNotes)
	} else {
		added, lastPos = rsa.getAddedSpace(constant.LAYOUT_WIDTH, constant.LAYOUT_INDENT_LENGTH, lastNote, &rightAlignOffset, totalNotes)
		staffMarginRight = constant.LAYOUT_WIDTH

	}
	params.SetMaxPositionX(ctx, lastPos)

	canv.Group("class='staff'")

	additionalMarginBottom := 0

	for mi, measure := range noteRenderer { // preparation adn precalculate
		alignJustify(measure, y, added, &count, mi, mi == len(noteRenderer)-1)
		rsa.Rhythm.Split(ctx, ts, measure)

		for notePos, note := range measure {
			if (len(note.Lyric) > 0 || note.Note > 0 || note.IsRest) && notePos == len(measure)-1 {
				xPos := note.PositionX
				noteStr := fmt.Sprintf("%d", note.Note)

				noteWidth := rsa.Lyric.CalculateLyricWidth(noteStr)
				xPos = xPos + rightAlignOffset - int(math.Round(noteWidth))

				note.PositionX = xPos
			}

			if (note.Barline != nil && note.Barline.Ending != nil) || note.Fermata != nil {
				additionalMarginBottom = 6
			}
		}
	}

	margin := gregorian.VMargin{} // empty margin

	stafflines := lines.NewLineStaffWithLines(ts, ks, y)
	stafflines.SetMarginRight(staffMarginRight)

	isGregorian := params.GetGregorianToggle(ctx)
	if isGregorian {
		canv.Group(`class="gregorian"`, "style='font-family:mozart11'")
		margin = rsa.Gregorian.RenderStaffLine(ctx, staffPos, y, canv, flatten, stafflines)
		rsa.Toping.RenderRepeatMeasure(ctx, y+10, canv, flatten, true) // for the gregorian
		canv.Gend()
	}

	yPos := y + additionalMarginBottom
	if isGregorian {
		yPos += gregorian.STAFF_OFFSET + (int(margin.Bottom.Y) - margin.DefaultBottom)

	}

	start, end := 0, 0
	for i, n := range flatten {
		hasHighlight := func(n *entity.NoteRenderer) bool {
			for _, l := range n.Lyric {
				if l.Highlights[0] >= 0 && l.Highlights[1] > 0 {
					return true
				}
			}
			return false
		}

		if hasHighlight(n) {
			if start == 0 {
				start = n.PositionX
			}

			nexthl := false
			if i < len(flatten)-1 {
				nexthl = hasHighlight(flatten[i+1])
			}

			yOffset := 0
			for idx, l := range n.Lyric {
				if l.Highlights[0] == 0 && l.Highlights[1] == 0 {
					continue
				}
				start = n.PositionX
				yOffset = (idx * lyric.LINE_BETWEEN_LYRIC)
				if i == 0 && (l.Syllabic != musicxml.LyricSyllabicTypeBegin && l.Syllabic != musicxml.LyricSyllabicTypeSingle) {
					// FIXME: what if the gregorian turned off?
					start = leftLayoutMargin + ((stafflines.GetLeftIndent(ctx, n.MeasureNumber) - leftLayoutMargin) / 2)
				}

				end = start + int(rsa.Lyric.CalculateLyricWidth(entity.LyricVal(l.Text).String()))
				isLastNote := (i == len(flatten)-1) || (i == len(flatten)-2 && flatten[i+1].Barline != nil)
				if start != 0 && end != 0 {
					rectEnd := end - start
					if isLastNote {
						rectEnd = lastPos - start
					} else if nexthl {
						rectEnd = (flatten[i+1].PositionX - n.PositionX) // - end
					}

					canv.Rect(start-2, yPos+yOffset+10, rectEnd+4, 24, `fill="#E3EFEC"`)
					start, end = 0, 0
				}
				// }
			}
			// FIXME: this was removed. why? this is needed for to end of line highlighting
			// if start != 0 {
			// 	canv.Rect(start, yPos+10, lastPos-start, 24, `fill="#E3EFEC"`)

			// }

		}

	}

	hypenYPos := map[string][]int64{}

	canv.Group(`class="numbered"`)
	offsetLyric := 0
	for mi, measure := range noteRenderer {

		canv.Group("class='measure-align'", fmt.Sprintf("number='%d'", measure[0].MeasureNumber))

		prev := []*entity.NoteRenderer{}
		if mi > 0 {
			prevMeasure := noteRenderer[mi-1]

			idx := -1
			for i := len(prevMeasure) - 1; i >= 0; i-- {
				if len(prevMeasure[i].Lyric) > 0 {
					idx = i
					break
				}
			}

			if idx >= 0 {
				prev = append(prev, prevMeasure[idx])

			}
		}
		yMap := rsa.Lyric.RenderLyrics(ctx, yPos+offsetLyric, canv, measure, prev...)
		for k, v := range yMap {
			if _, ok := hypenYPos[k]; ok {
				hypenYPos[k] = v
			} else {
				hypenYPos[k] = append(hypenYPos[k], v...)

			}
		}
		canv.Group("class='note'", "style='font-family:Old Standard TT;font-size:16px'")
		rsa.Numbered.RenderNote(ctx, canv, measure, yPos, rightAlignOffset)
		rsa.Rhythm.RenderBeam(ctx, yPos, canv, ts, measure)

		canv.Group("class='staff-text'")

		yWithOffset := y + 10
		gregorianStaff := []lines.LineStaff{stafflines}
		if !isGregorian {
			yWithOffset = y
			gregorianStaff = []lines.LineStaff{}
		}
		rsa.Text.RenderMeasureText(ctx, yWithOffset, canv, measure, gregorianStaff...)
		rsa.Toping.RenderStaffLineDash(measure, canv, yWithOffset, gregorianStaff...)
		rsa.Toping.RenderTuplet(ctx, yPos, canv, measure)

		canv.Gend()

		canv.Gend()
		canv.Gend()

	}

	rsa.Lyric.RenderHypen(ctx, hypenYPos, canv, flatten)
	rsa.Rhythm.RenderSlurTies(ctx, yPos, canv, slurTiesNote, float64(lastPos))
	rsa.Toping.RenderRepeatMeasure(ctx, yPos, canv, flatten) // for the numbered
	canv.Gend()
	canv.Gend()

	// canv.Circle(int(margin.Top.X), int(margin.Top.Y), 2, "stroke-width:1;fill:none;stroke:#FF0000")
	// canv.Circle(int(margin.Bottom.X), int(margin.Bottom.Y), 2, "stroke-width:1;fill:none;stroke:#FF0000")

	return int(margin.Bottom.Y) - margin.DefaultBottom

}

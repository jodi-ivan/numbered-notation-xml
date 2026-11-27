package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"

	"github.com/jodi-ivan/numbered-notation-xml/internal/barline"
	"github.com/jodi-ivan/numbered-notation-xml/internal/constant"
	"github.com/jodi-ivan/numbered-notation-xml/internal/entity"
	"github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"
	"github.com/jodi-ivan/numbered-notation-xml/internal/renderer"
	"github.com/jodi-ivan/numbered-notation-xml/internal/repeat"
	svc "github.com/jodi-ivan/numbered-notation-xml/svc/entity"
	"github.com/jodi-ivan/numbered-notation-xml/svc/repository"
	"github.com/jodi-ivan/numbered-notation-xml/utils/canvas"
	"github.com/jodi-ivan/numbered-notation-xml/utils/config"
	"github.com/jodi-ivan/numbered-notation-xml/utils/params"
	"github.com/jodi-ivan/numbered-notation-xml/utils/search"
)

type Usecase interface {
	RenderHymn(ctx context.Context, canv canvas.Canvas, hymnNum int, variant ...string) error
	Lookup(ctx context.Context, term string) ([]svc.SearchMatch, error)
	Autocomplete(ctx context.Context, term string) ([]HighlightSearchResult, error)
	Highlight(ctx context.Context, hits []svc.SearchMatch) []HighlightSearchResult
}

type interactor struct {
	config   config.Config
	repo     repository.Repository
	renderer renderer.Renderer

	searchProvider search.Provider
}

func New(config config.Config, repo repository.Repository, renderer renderer.Renderer, searchProvider search.Provider) Usecase {
	return &interactor{
		config:   config,
		repo:     repo,
		renderer: renderer,

		searchProvider: searchProvider,
	}
}

func ProcessRepeats(ctx context.Context, music *musicxml.MusicXML) {

	repeats := repeat.Collect(music.Part.Measures)

	if len(repeats) == 0 {
		return
	}
	params.SetRepeats(ctx, repeats)

	bli := barline.NewBarline()

	measureMap := map[int]*musicxml.Measure{}
	syllCountMeasure := map[int][2]int{}

	// lastSyllBefore := 0
	// lastMeasure := 0
	for i, measure := range music.Part.Measures {
		measureMap[measure.Number] = &music.Part.Measures[i]
		count := 0
		for _, a := range measure.Appendix {
			if n, err := a.ParseAsNote(); err == nil && len(n.Lyric) > 0 {
				count++
			}
		}

		lastMeasureCount := 1
		if len(syllCountMeasure) > 0 {
			lastMeasureCount = syllCountMeasure[measure.Number-1][1] + 1
		}

		bl, _ := bli.GetRendererLeftBarline(measure, constant.LAYOUT_INDENT_LENGTH, nil)
		if bl == nil {
			_, bl = bli.GetRendererRightBarline(measure, constant.LAYOUT_INDENT_LENGTH)
		}

		syllCountMeasure[measure.Number] = [2]int{lastMeasureCount, lastMeasureCount + count - 1}

	}
	for _, repeat := range repeats {
		for start := repeat[0]; start <= repeat[1]; start++ {
			var barlineEnding *musicxml.BarlineEnding

			bl, _ := bli.GetRendererLeftBarline(*measureMap[start], constant.LAYOUT_INDENT_LENGTH, nil)
			if bl == nil {
				_, bl = bli.GetRendererRightBarline(*measureMap[start], constant.LAYOUT_INDENT_LENGTH)
			}

			if bl != nil {
				barlineEnding = bl.Barline.Ending
			}
			repeatType := musicxml.RepeatInfoTypeMiddle
			switch start {
			case repeat[0]:
				repeatType = musicxml.RepeatInfoTypeOpening
			case repeat[1]:
				repeatType = musicxml.RepeatInfoTypeClosing
			}
			idx := start
			if barlineEnding != nil {
				measureOffset, _ := strconv.Atoi(barlineEnding.Number)
				idx -= measureOffset
			}
			measureMap[start].RepeatInfo = &musicxml.RepeatInfo{
				Type:          repeatType,
				SyllCntStart:  syllCountMeasure[idx][0],
				SyllCntEnd:    syllCountMeasure[idx][1],
				OffsetStart:   syllCountMeasure[repeat[1]][1],
				MeasureNumber: start,
				BarlineEnding: barlineEnding,
			}

		}

		if measureMap[repeat[1]].RepeatInfo.BarlineEnding != nil {
			nextMeasure := repeat[1] + 1

			measureMap[nextMeasure].RepeatInfo = &musicxml.RepeatInfo{
				Type:          musicxml.RepeatInfoTypeClosing,
				SyllCntStart:  syllCountMeasure[nextMeasure][0],
				SyllCntEnd:    syllCountMeasure[nextMeasure][1],
				OffsetStart:   syllCountMeasure[nextMeasure][1],
				MeasureNumber: nextMeasure,
				BarlineEnding: &musicxml.BarlineEnding{
					Number: "2",
				},
			}
		}
	}
}
func (i *interactor) Lookup(ctx context.Context, term string) ([]svc.SearchMatch, error) {
	query := search.BuildQuery(ctx, term)
	hits, err := i.searchProvider.Search(ctx, query)
	if err != nil {
		return nil, err
	}

	result := []svc.SearchMatch{}

	for _, hit := range hits.Hits {
		result = append(result, search.NewSearchMatch(hit))
	}

	i.rankSearchResult(ctx, result)
	return result, nil

}

func (i *interactor) RenderHymn(ctx context.Context, canv canvas.Canvas, hymnNum int, variant ...string) error {
	filepath := fmt.Sprintf("%s%s-%03d.musicxml", i.config.MusicXML.Path, i.config.MusicXML.FilePrefix, hymnNum)
	if len(variant) > 0 {
		filepath = fmt.Sprintf("%s%s-%03d%s.musicxml", i.config.MusicXML.Path, i.config.MusicXML.FilePrefix, hymnNum, variant[0])
	}
	music, err := i.repo.GetMusicXML(ctx, filepath)
	if err != nil {
		flow := canv.Delegator().OnError(err)
		if flow != canvas.DelegatorErrorFlowControlIgnore {
			return err
		}
	}

	ProcessRepeats(ctx, &music)

	metaData, err := i.repo.GetHymnMetaData(ctx, hymnNum, variant...)
	if err != nil {
		flow := canv.Delegator().OnError(err)
		if flow != canvas.DelegatorErrorFlowControlIgnore {
			return err
		}
	}

	param, _ := params.GetParamFromContext(ctx)
	if param.DirectReport != nil {
		go func() {
			param.DirectReport.TotalVerse <- len(metaData.Verse)
		}()
	}

	if param.QueryHighlight != "" {
		searchQuery := search.BuildQuery(ctx, param.QueryHighlight, search.WithDocIDs(fmt.Sprintf("%d%s", metaData.HymnID, metaData.Variant.String)))
		hits, err := i.searchProvider.Search(ctx, searchQuery)
		if err != nil {
			log.Printf("[RenderHymn] failed to lookup highlight, err %s\n", err.Error())
			return err // TODO: shouldn't this be optional?
		}

		highlights := []HighlightSearchResult{}

		for _, hit := range hits.Hits {
			highlights = append(highlights, highlightOne(search.NewSearchMatch(hit), false))
		}

		spans := map[string][]Span{}

		for _, h := range highlights {
			if len(h.Title.Spans) > 0 {
				spans["title"] = h.Title.Spans
			}

			for v, verseHit := range h.Verse {
				spans[strconv.Itoa(v)] = verseHit.SpanVerse
			}

			if len(param.HighlighterRepeat) == 0 { // only interested the first verse mapping
				param.HighlighterRepeat = map[string]params.Span{}
				for k, v := range h.ContentMapping {
					param.HighlighterRepeat[k] = params.Span{v.Start, v.End}
				}
			}

		}
		param.Hightliter = map[string][]params.Span{}
		for k, v := range spans {

			if len(param.Hightliter[k]) == 0 {
				param.Hightliter[k] = []params.Span{}
			}

			for _, sv := range v {
				param.Hightliter[k] = append(param.Hightliter[k], params.Span{sv.Start, sv.End})
			}
		}
	}

	metaWithParsedVerse := &entity.HymnMetaData{
		HymnMetadata: metaData,
		ParsedVerse:  map[int][][]entity.LyricWordVerse{},
	}

	for i, v := range metaData.Verse {
		whole := [][]entity.LyricWordVerse{}

		err := json.Unmarshal([]byte(v.Content.String), &whole)
		if err != nil {
			log.Printf("[RenderHymn] failed to unmarshal for verse, err %s\n", err.Error())
			return err
		}

		metaWithParsedVerse.ParsedVerse[i] = whole

	}

	canv.Delegator().OnBeforeStartWrite()

	i.renderer.Render(ctx, music, canv, metaWithParsedVerse)

	return nil
}

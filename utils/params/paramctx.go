package params

import (
	"context"
	"strings"
	"time"

	"github.com/jodi-ivan/numbered-notation-xml/utils/config"
)

type Span [2]int

const PARAM_CTX_KEY = "param"

type Param struct {
	Gregorian       bool
	Verse           int
	SingleVerseMode bool
	QueryHighlight  string
	Hightliter      map[string][]Span
	HightliterCtr   int
	RepeatMeasures  [][2]int

	HighlighterRepeat map[string]Span

	Diagnostic   *DiagParam
	Render       *RenderParam
	DirectReport *DirectReport
}

type paramCtx struct {
	ctx   context.Context
	Param *Param
}

func (pc *paramCtx) Deadline() (deadline time.Time, ok bool) {
	return pc.ctx.Deadline()
}
func (pc *paramCtx) Done() <-chan struct{} {
	return pc.ctx.Done()
}
func (pc *paramCtx) Err() error {
	return pc.ctx.Err()
}
func (pc *paramCtx) Value(key any) any {
	strKey, ok := key.(string)
	if ok && strKey == PARAM_CTX_KEY {
		return pc.Param
	}

	return pc.ctx.Value(key)
}

func Highlight(snippet string, spans []Span, offset int, x, y float64, secondary ...bool) (string, []string, []string) {
	parts := []string{}
	currentIndex := 0
	highlights := []string{}
	spanword := []string{}

	style := `#347A70`
	if len(secondary) > 0 && !secondary[0] {
		style = `#233D3C;`

	}

	for _, span := range spans {
		start := span[0] + offset
		end := span[1] + offset
		if end > len(snippet) {
			end = len(snippet) - 1
		}

		// Add the plain text before the current span
		if start > currentIndex {
			parts = append(parts, snippet[currentIndex:start])
		}

		// Add the highlighted text
		highlightedText := snippet[start:end]
		// Simple marker for highlighting in plain text output
		highlights = append(highlights, snippet[:start])
		spanword = append(spanword, highlightedText)

		parts = append(parts, `<tspan fill="`+style+`" style="font-weight: bolder">`+highlightedText+"</tspan>")

		currentIndex = end
	}

	// Add any remaining text after the last span
	if currentIndex < len(snippet) {
		parts = append(parts, snippet[currentIndex:])
	}

	return strings.Join(parts, ""), highlights, spanword
}

func NewParamContext(ctx context.Context, param *Param) context.Context {
	ctx = context.WithValue(ctx, PARAM_CTX_KEY, param)
	return &paramCtx{
		ctx:   ctx,
		Param: param,
	}
}
func GetParamFromContext(ctx context.Context) (*Param, bool) {
	pCtx, ok := ctx.(*paramCtx)
	if ok && pCtx != nil {
		return pCtx.Param, true
	}

	param, ok := ctx.Value(PARAM_CTX_KEY).(*Param)
	if !ok {
		return &Param{}, false
	}

	return param, true

}
func GetGregorianToggle(ctx context.Context) bool {
	p, ok := GetParamFromContext(ctx)
	/*
		|  ok  |   greogrian  |  want  |
		+------+--------------+--------+
		|   F  |   ? (any)    |   T    |
		|   T  |      T       |   T    |
		|   T  |      F       |   F    |

	*/
	return !ok || p.Gregorian
}

func GetDeviceInformation(ctx context.Context) *config.DeviceDimensions {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return nil
	}
	dims, found := config.DeviceTypeMap[p.Render.DeviceType]
	if !found {
		return nil
	}
	return &dims
}

// GetDeviceDimensions retrieves the device dimensions based on context and provided parameters.
func GetDeviceDimensions(ctx context.Context) (int, bool) {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return -1, false
	}

	dims, found := config.DeviceTypeMap[p.Render.DeviceType]
	if !found {
		return -1, false
	}

	if p.Render.Orientation == OrientationPortrait {
		return dims.PortraitW, true
	}
	return dims.LandscapeW, true
}

// SetMaxNoteWith sets the maximum note width for the RenderParam.
func SetMaxNoteWith(ctx context.Context, value int) {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return
	}

	if value > p.Render.MaxNoteWidth {
		p.Render.MaxNoteWidth = value
	}
}

// GetMaxPositionX retrieves the maximum note position X from the context.
func GetMaxPositionX(ctx context.Context) int {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return 0
	}
	return p.Render.MaxPositionX
}

// SetMaxPositionX sets the maximum note position X for the RenderParam in the context.
func SetMaxPositionX(ctx context.Context, value int) {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return
	}
	p.Render.MaxPositionX = value
}

func IgnoreNewLine(ctx context.Context) bool {
	p, ok := GetParamFromContext(ctx)
	if !ok || p.Render == nil {
		return false
	}

	return true
}

func SetRepeats(ctx context.Context, repeats [][2]int) {
	p, ok := GetParamFromContext(ctx)
	if !ok {
		return
	}
	p.RepeatMeasures = repeats

}

func GetRepeats(ctx context.Context) [][2]int {
	p, ok := GetParamFromContext(ctx)
	if !ok {
		return nil
	}
	return p.RepeatMeasures

}

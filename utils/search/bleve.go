package search

import (
	"context"
	"errors"
	"log"
	"sort"
	"strings"

	"github.com/blevesearch/bleve/v2"
	core "github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/custom"
	"github.com/blevesearch/bleve/v2/analysis/char/asciifolding"
	"github.com/blevesearch/bleve/v2/analysis/char/regexp"
	"github.com/blevesearch/bleve/v2/analysis/token/lowercase"
	"github.com/blevesearch/bleve/v2/analysis/token/ngram"
	"github.com/blevesearch/bleve/v2/analysis/tokenizer/unicode"
	"github.com/blevesearch/bleve/v2/search"
	"github.com/blevesearch/bleve/v2/search/query"
	"github.com/jodi-ivan/numbered-notation-xml/cmd/lab/search/stem"
	_ "github.com/jodi-ivan/numbered-notation-xml/cmd/lab/search/stem"
	"github.com/jodi-ivan/numbered-notation-xml/svc/entity"
	"github.com/jodi-ivan/numbered-notation-xml/utils/config"
)

func init() {
	indexMapping := core.NewIndexMapping()
	var err error

	charFilters := []string{asciifolding.Name}
	for _, r := range stem.ElisionRules {
		err := indexMapping.AddCustomCharFilter(r.Name, map[string]interface{}{
			"type":    regexp.Name,
			"regexp":  r.Pattern,
			"replace": r.Replace,
		})
		if err != nil {
			log.Fatal(err)

		}
		charFilters = append(charFilters, r.Name)
	}

	if err := indexMapping.AddCustomAnalyzer("indonesian", map[string]interface{}{
		"type":          custom.Name,
		"char_filters":  charFilters,
		"tokenizer":     unicode.Name,
		"token_filters": []string{lowercase.Name, "indonesian_stem"},
	}); err != nil {
		panic(err)
	}

	// 1. Create a custom token filter for n-grams (3 to 6 characters is usually sweet spot)
	err = indexMapping.AddCustomTokenFilter("my_ngram",
		map[string]interface{}{
			"type": ngram.Name,
			"min":  3,
			"max":  6,
		})
	if err != nil {
		log.Fatal(err)
	}
	// 2. Create an analyzer using that filter
	err = indexMapping.AddCustomAnalyzer("part_word_analyzer",
		map[string]interface{}{
			"type":      "custom",
			"tokenizer": "unicode",
			"token_filters": []string{
				lowercase.Name,
				"my_ngram",
			},
		})
	if err != nil {
		log.Fatal(err)
	}

}

type queryOption struct {
	withContentMap bool
}

type QueryOption func(*queryOption) query.Query

func WithDocIDs(id ...string) QueryOption {
	return func(qo *queryOption) query.Query {
		qo.withContentMap = true
		return core.NewDocIDQuery(id)
	}
}

type Provider interface {
	Close() error
	Search(ctx context.Context, req *core.SearchRequest) (*core.SearchResult, error)
	Autocomplete(ctx context.Context, term string) (*core.SearchResult, error)
	Analyzer(term string) []string
}
type index struct {
	bleveIndex core.Index
	open       bool
}

func (i index) Analyzer(term string) []string {
	result := []string{}
	analyzer := ((i.bleveIndex.Mapping()).AnalyzerNamed("indonesian"))
	for _, t := range analyzer.Analyze([]byte(term)) {
		result = append(result, string(t.Term))
	}

	return result
}

func (i index) Close() error {
	if !i.open {
		return nil
	}
	return i.bleveIndex.Close()
}

func (i index) Search(ctx context.Context, req *core.SearchRequest) (*core.SearchResult, error) {
	req.Highlight = core.NewHighlight()
	req.Explain = true
	searchResult, err := i.bleveIndex.Search(req)

	if err != nil {
		return nil, err
	}

	return searchResult, nil
}

func (i index) Autocomplete(ctx context.Context, term string) (*core.SearchResult, error) {

	var terms []string
	m := i.bleveIndex.Mapping()
	for _, t := range m.AnalyzerNamed("autocomplete").Analyze([]byte(term)) {
		terms = append(terms, string(t.Term))
	}
	if len(terms) == 0 {
		return nil, errors.New("no terms with supported map found.")
	}

	var qs []query.Query
	for i, term := range terms {
		if i < len(terms)-1 {
			tq := bleve.NewMatchQuery(term) // finished words: exact
			tq.SetField("title_ngram")
			tq.Analyzer = "autocomplete"
			qs = append(qs, tq)
		} else {
			pq := bleve.NewPrefixQuery(term) // word being typed: prefix
			pq.SetField("title_ngram")
			qs = append(qs, pq)
		}
	}

	queries := core.NewConjunctionQuery(qs...)
	searchRequest := core.NewSearchRequest(queries)
	searchRequest.Size = 5
	searchRequest.IncludeLocations = true
	searchRequest.Fields = []string{"title", "hymn_no", "variant"}

	return i.bleveIndex.Search(searchRequest)
}

func BuildQuery(ctx context.Context, term string, opts ...QueryOption) *core.SearchRequest {
	q := core.NewMatchQuery(term)
	q.SetField("content")

	q2 := core.NewMatchQuery(term)
	q2.SetField("verses.content")

	q3 := core.NewMatchQuery(term)
	q3.SetField("title")

	combined1 := core.NewDisjunctionQuery(q, q2, q3)

	qo := &queryOption{}
	queries := []query.Query{combined1}
	for _, opt := range opts {
		query := opt(qo)
		queries = append(queries, query)
	}

	searchRequest := core.NewSearchRequest(core.NewConjunctionQuery(queries...))
	searchRequest.IncludeLocations = true
	searchRequest.Fields = []string{"hymn_no", "content", "title", "verses.no", "verses.content", "verses.start", "verses.end", "variant", "original_title"}
	if qo.withContentMap {
		searchRequest.Fields = append(searchRequest.Fields, "content_map.key", "content_map.start", "content_map.end")
	}
	searchRequest.Highlight = core.NewHighlight()
	searchRequest.Explain = true

	return searchRequest
}

func NewSearhProvider(conf config.Config) (Provider, error) {
	idx, err := core.Open(conf.Bleve.IndexPath)
	if err != nil {
		return nil, err
	}
	result := &index{
		bleveIndex: idx,
		open:       true,
	}
	return result, nil
}

func NewSearchMatch(hit *search.DocumentMatch) entity.SearchMatch {
	m := entity.SearchMatch{
		TitleSuggestion: entity.TitleSuggestion{
			Score:    hit.Score,
			FieldHit: map[string][]entity.HitPosition{},
			Title:    asString(hit.Fields["title"]),
			HymnNo:   asInt(hit.Fields["hymn_no"]),
			Variant:  asString(hit.Fields["variant"]),
		},
		Content:       asString(hit.Fields["content"]),
		ContentVerse:  asString(hit.Fields["verses.content"]),
		VersePosNo:    asNumeric[float64](hit.Fields["verses.no"]),
		VersePosStart: asNumeric[float64](hit.Fields["verses.start"]),
		VersePosEnd:   asNumeric[float64](hit.Fields["verses.end"]),

		ContentMapStart: asNumeric[int](hit.Fields["content_map.start"]),
		ContentMapEnd:   asNumeric[int](hit.Fields["content_map.end"]),
		ContentMapKey:   asStrings(hit.Fields["content_map.key"]),
	}

	// hit.Locations: field -> term -> []*Location
	for field, terms := range hit.Locations {
		for _, locs := range terms {
			for _, l := range locs {
				m.FieldHit[field] = append(m.FieldHit[field], entity.HitPosition{
					Pos:   int(l.Pos),
					Start: int(l.Start),
					End:   int(l.End),
				})
			}
		}
	}
	for _, ps := range m.FieldHit {
		sort.Slice(ps, func(i, j int) bool { return ps[i].Start < ps[j].Start })
	}
	return m
}

func asString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case []interface{}:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func asStrings(v interface{}) []string {
	collection, ok := v.([]interface{})
	if !ok {
		return nil
	}

	result := make([]string, 0, len(collection))

	for _, v := range collection {
		result = append(result, v.(string))
	}
	return result
}

func asInt(v interface{}) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

func asNumeric[T float64 | int](v interface{}) []T {
	switch t := v.(type) {
	case float64:
		return []T{T(t)}
	case int:
		return []T{T(t)}
	case []interface{}:
		out := make([]T, 0, len(t))
		for _, e := range t {
			switch n := e.(type) {
			case float64:
				out = append(out, T(n))
			case int:
				out = append(out, T(n))
			}
		}
		return out
	}
	return nil
}

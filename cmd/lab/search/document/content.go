package document

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"unicode"

	"github.com/jodi-ivan/numbered-notation-xml/internal/entity"
	"github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"
	"github.com/jodi-ivan/numbered-notation-xml/internal/repeat"
	"github.com/jodi-ivan/numbered-notation-xml/svc/repository"
)

func GetKeyWithSuffix(input map[string]SpanWithKey, suffix int, minMeasure ...int) []string {
	var keys []string
	for key := range input {
		parts := strings.Split(key, ":")
		if len(parts) == 3 && parts[2] == fmt.Sprintf("%d", suffix) {
			keys = append(keys, key)
		}
	}
	return keys
}

func BuildContent(ctx context.Context, repo repository.Repository, metadata *repository.HymnMetadata, verse int) (string, []SpanWithKey) {
	if verse == 1 {
		contentMap := map[string]SpanWithKey{}
		path := fmt.Sprintf("files/scores/musicxml/kj-%03d.musicxml", metadata.Number)
		if metadata.Variant.String != "" {
			path = fmt.Sprintf("files/scores/musicxml/kj-%03d%s.musicxml", metadata.Number, metadata.Variant.String)
		}
		xmls, err := repo.GetMusicXML(context.Background(), path)
		if err != nil {
			log.Println("failed to get the xml data, err:", err.Error())
			return "", nil
		}

		for _, measure := range xmls.Part.Measures {
			measure.Build(ctx)
		}

		repeats := repeat.Collect(xmls.Part.Measures)

		lCounter := map[int]int{}

		lMapper := map[int]string{}
		prevTotalLyric := -1
		for _, measure := range xmls.Part.Measures {
			measure.Build(ctx)

			for ni, note := range measure.Notes {
				if len(note.Lyric) == 0 {
					continue
				}

				if prevTotalLyric != len(note.Lyric) && prevTotalLyric != -1 {
					keys := GetKeyWithSuffix(contentMap, 2)

					for _, key := range keys {
						sp := contentMap[key]
						sp.Start += len(lMapper[1])
						sp.End += len(lMapper[1])
						contentMap[key] = sp
					}

					lMapper[1] += lMapper[2]
					lCounter[1] += len(lMapper[2])
					lMapper[2] = ""
					lCounter[2] = 0

				}

				for _, l := range note.Lyric {
					syl := ""

					for _, s := range l.Text {
						syl += s.Value
					}
					// li := lyric.NewLyric()
					if unicode.IsDigit(rune(syl[0])) {
						syl = syl[2:]
					}
					lMapper[l.Number] += syl
					before := lCounter[l.Number]
					lCounter[l.Number] += len(syl)

					if l.Syllabic == musicxml.LyricSyllabicTypeEnd || l.Syllabic == musicxml.LyricSyllabicTypeSingle {
						lMapper[l.Number] += " "
						lCounter[l.Number] += 1

					}
					if len(repeats) > 0 {
						key := fmt.Sprintf("%d:%d:%d", measure.Number, ni, l.Number)
						contentMap[key] = SpanWithKey{Span: Span{before, lCounter[l.Number]}, Key: key, Syll: syl}
					}

				}

				prevTotalLyric = len(note.Lyric)
			}
		}

		for part := 2; part <= 4; part++ {
			if lMapper[part] != "" {
				lMapper[1] += lMapper[part] + " "
				lMapper[2] = ""
				lCounter[1] += len(lMapper[part])
				// FIXME: flatten here.
			}
		}

		flatten := make([]SpanWithKey, 0, len(contentMap))

		for _, v := range contentMap {
			flatten = append(flatten, v)
		}

		return lMapper[1], flatten

	}

	result := ""

	if _, ok := metadata.Verse[verse]; !ok {
		return "", nil
	}
	whole := [][]entity.LyricWordVerse{}

	err := json.Unmarshal([]byte(metadata.Verse[verse].Content.String), &whole)
	if err != nil {
		log.Println("[RenderVerse] failed to unmarshal, err ", err)
	}

	for _, line := range whole {
		for _, word := range line {
			result += word.Word + " "
		}
	}

	return result, nil
}

func buildContentWithOffsets(verses []VerseDoc) (string, []VerseDoc) {
	var sb strings.Builder
	for i := range verses {
		verses[i].Start = sb.Len()
		sb.WriteString(verses[i].Content)
		verses[i].End = sb.Len()
	}
	return sb.String(), verses
}

package repeat

import "github.com/jodi-ivan/numbered-notation-xml/internal/musicxml"

func Collect(measures []musicxml.Measure) [][2]int {
	result := [][2]int{}
	// check if there is any repeat at all
	for i := 0; i < len(measures); i++ {
		for _, b := range measures[i].Barline {
			if b.Repeat == nil {
				continue
			}
			switch b.Repeat.Direction {
			case musicxml.BarLineRepeatDirectionForward:
				result = append(result, [2]int{measures[i].Number})
			case musicxml.BarLineRepeatDirectionBackward:
				// closing
				if len(result) == 0 {
					result = append(result, [2]int{1}) // beginning of the measure
				}
				lastKnown := result[len(result)-1]
				lastKnown[1] = measures[i].Number
				result[len(result)-1] = lastKnown
			}
		}
	}
	return result
}

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	qrtx "github.com/millerscout/qrtx/src/core"
)

// pickerPage is how many matches the picker shows at once.
const pickerPage = 20

// pickPlace shows places as a numbered list and reads lines through ask: a
// number picks from the list on screen, any other text filters the list
// (case-insensitive, over the label, slug and id), and an empty line or the
// end of input gives up (the caller then asks for the id by hand). It returns
// the chosen place's id.
func pickPlace(stdout io.Writer, noun string, places []qrtx.Place) (string, bool) {
	filter := ""
	for {
		shown := filterPlaces(places, filter)
		switch {
		case len(shown) == 0:
			fmt.Fprintf(stdout, "no %s matches %q\n", noun, filter)
			shown = nil
		default:
			if filter != "" {
				fmt.Fprintf(stdout, "%d of %d %ss match %q\n", len(shown), len(places), noun, filter)
			}
			page := shown
			if len(page) > pickerPage {
				page = page[:pickerPage]
			}
			for i, p := range page {
				fmt.Fprintf(stdout, "  %2d. %s  (%s)\n", i+1, p.Label, p.Detail)
			}
			if more := len(shown) - len(page); more > 0 {
				fmt.Fprintf(stdout, "  +%d more, type to narrow\n", more)
			}
			shown = page
		}
		line := ask(stdout, fmt.Sprintf("Pick a %s by number, type to filter, or press Enter to type the id: ", noun))
		if line == "" {
			return "", false
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(shown) {
			return shown[n-1].ID, true
		}
		for _, p := range places {
			if p.ID == line {
				return p.ID, true
			}
		}
		filter = line
	}
}

// filterPlaces keeps the places whose label, detail or id contain every word
// of filter, ignoring case.
func filterPlaces(places []qrtx.Place, filter string) []qrtx.Place {
	words := strings.Fields(strings.ToLower(filter))
	if len(words) == 0 {
		return places
	}
	var out []qrtx.Place
	for _, p := range places {
		hay := strings.ToLower(p.Label + " " + p.Detail + " " + p.ID)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, w)
		}
		if ok {
			out = append(out, p)
		}
	}
	return out
}

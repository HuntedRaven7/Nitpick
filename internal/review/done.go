package review

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	// itemRef matches the [N] labels Format puts on review items, plus the
	// #N and "item N" spellings agents commonly use when reporting back.
	itemRef = regexp.MustCompile(`\[(\d+)\]|#(\d+)|\b(?i:item|comment|thread)\s*#?(\d+)\b`)

	// doneMarker matches words and glyphs agents use to say an item is finished.
	doneMarker = regexp.MustCompile(`(?i)\b(?:done|fixed|resolved|completed|complete|handled|addressed|closed)\b|✓|☑|✔|✅|\[[xX]\]`)
)

// doneItems scans agent output for review item numbers reported as finished.
// An item counts as done when its number and a done marker appear on the same
// line, which keeps a bare "all done" summary from matching every item.
func doneItems(output string) map[int]bool {
	done := make(map[int]bool)
	for _, line := range strings.Split(output, "\n") {
		if !doneMarker.MatchString(line) {
			continue
		}
		for _, ref := range itemRef.FindAllStringSubmatch(line, -1) {
			for _, group := range ref[1:] {
				if group == "" {
					continue
				}
				n, err := strconv.Atoi(group)
				if err == nil && n > 0 {
					done[n] = true
				}
			}
		}
	}
	return done
}

// DoneThreadIDs returns the IDs of unresolved threads the agent marked done in
// output. threads must be in the same order as the items in Format's prompt,
// so [1] maps to threads[0]. Only still-unresolved threads are returned.
func DoneThreadIDs(output string, threads []Comment) []string {
	marked := doneItems(output)
	var ids []string
	seen := make(map[string]bool)
	for i, c := range threads {
		if marked[i+1] && !c.Resolved && !seen[c.ID] {
			ids = append(ids, c.ID)
			seen[c.ID] = true
		}
	}
	return ids
}

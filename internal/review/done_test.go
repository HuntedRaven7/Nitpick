package review

import (
	"reflect"
	"testing"
)

func TestDoneItemsDetectsCommonMarkers(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   map[int]bool
	}{
		{
			name:   "done word with item label",
			output: "I addressed the feedback:\n[1] done\n[2] fixed\n",
			want:   map[int]bool{1: true, 2: true},
		},
		{
			name:   "several labels on one marked line",
			output: "Done: [1] [3]\n[2] declined because it breaks the API",
			want:   map[int]bool{1: true, 3: true},
		},
		{
			name:   "check glyphs and checkbox",
			output: "✓ [4]\n- [x] [5] updated the guard\n☑ [6]",
			want:   map[int]bool{4: true, 5: true, 6: true},
		},
		{
			name:   "hash and item spellings",
			output: "#7 resolved\nitem 8 handled\ncomment #9 completed",
			want:   map[int]bool{7: true, 8: true, 9: true},
		},
		{
			name:   "no markers",
			output: "Working on [1] and [2] now.",
			want:   map[int]bool{},
		},
		{
			name:   "summary without item label",
			output: "All done — every comment handled.",
			want:   map[int]bool{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := doneItems(tc.output); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("doneItems(%q) = %v, want %v", tc.output, got, tc.want)
			}
		})
	}
}

func TestDoneThreadIDsMapsOnlyUnresolvedThreads(t *testing.T) {
	threads := []Comment{
		{ID: "a", File: "a.txt", Line: 2},
		{ID: "b", File: "b.txt", Line: 5, Resolved: true},
		{ID: "c", File: "c.txt", Line: 9},
	}
	// [2] is the resolved thread; [4] is outside the review.
	output := "[1] fixed\n[2] done\n[3] resolved\n[4] done\n"

	got := DoneThreadIDs(output, threads)
	want := []string{"a", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DoneThreadIDs() = %v, want %v", got, want)
	}
	if got := DoneThreadIDs("still working on [1]", threads); len(got) != 0 {
		t.Fatalf("DoneThreadIDs() with no markers = %v, want none", got)
	}
}

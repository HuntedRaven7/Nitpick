package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func typeName(m *model, s string) *model {
	for _, r := range s {
		m = press(m, r)
	}
	return m
}

func enter(m *model) *model {
	return send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
}

func TestNamedDraftStartReopenAndDefaultSurvives(t *testing.T) {
	root := t.TempDir()
	m := New(root, DefaultDraftPath(root), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	m = press(m, 'D')
	if m.screen != screenDraft {
		t.Fatalf("screen = %v, want draft picker", m.screen)
	}
	m = press(m, 'n')
	if m.screen != screenDraftName {
		t.Fatalf("screen = %v, want draft name input", m.screen)
	}

	m = typeName(m, "API Review")
	m = enter(m)
	wantPath, err := review.DraftPath(root, "API Review")
	if err != nil {
		t.Fatal(err)
	}
	if m.screen != screenReview {
		t.Fatalf("screen = %v, want review", m.screen)
	}
	if m.draftPath != wantPath {
		t.Fatalf("draftPath = %q, want %q", m.draftPath, wantPath)
	}
	if _, err := os.Stat(DefaultDraftPath(root)); !os.IsNotExist(err) {
		t.Errorf("default draft should not be created by a named draft: %v", err)
	}

	m.review.Add(review.NewComment("a.txt", 1, "named note"))
	m.saveDraft()
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "named note") {
		t.Errorf("named draft = %s", data)
	}

	m = press(m, 'D')
	if len(m.drafts) != 2 || m.drafts[1].Name != "api-review" {
		t.Fatalf("drafts = %+v, want default and api-review", m.drafts)
	}
	m = press(m, 'j')
	m = enter(m)
	if len(m.review.Comments) != 1 || m.review.Comments[0].Body != "named note" {
		t.Fatalf("reopened comments = %+v", m.review.Comments)
	}
	if m.draftPath != wantPath {
		t.Fatalf("reopened path = %q, want %q", m.draftPath, wantPath)
	}

	m = press(m, 'D')
	m = enter(m)
	if m.draftPath != DefaultDraftPath(root) {
		t.Fatalf("default path = %q, want %q", m.draftPath, DefaultDraftPath(root))
	}
	if len(m.review.Comments) != 0 {
		t.Fatalf("default draft should be empty, got %+v", m.review.Comments)
	}
}

func TestNamedDraftFollowsWorktree(t *testing.T) {
	root, linked := makeRepoWithWorktree(t)
	linkedDraft, err := review.DraftPath(linked, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	saved := review.Review{}
	saved.Add(review.NewComment("a.txt", 2, "linked note"))
	if err := review.Save(linkedDraft, saved); err != nil {
		t.Fatal(err)
	}

	m := New(root, DefaultDraftPath(root), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if err := m.switchDraft("alpha"); err != nil {
		t.Fatal(err)
	}
	rootDraft, err := review.DraftPath(root, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if m.draftPath != rootDraft {
		t.Fatalf("draftPath = %q, want %q", m.draftPath, rootDraft)
	}
	want, err := review.DraftPath(linked, "alpha")
	if err != nil {
		t.Fatal(err)
	}

	m = press(m, 'j')
	m = enter(m)
	if m.draftPath != want {
		t.Fatalf("draftPath = %q, want %q", m.draftPath, want)
	}
	if len(m.review.Comments) != 1 || m.review.Comments[0].Body != "linked note" {
		t.Fatalf("comments = %+v, want linked note", m.review.Comments)
	}
}

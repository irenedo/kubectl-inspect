package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/irenedo/kubectl-inspect/pkg/explain"
)

func searchFixture(t *testing.T) Model {
	t.Helper()
	m, _ := newTestModel(t)
	image := &explain.Node{Name: "image", Path: "spec.containers.image", Depth: 2}
	policy := &explain.Node{Name: "imagePullPolicy", Path: "spec.containers.imagePullPolicy", Depth: 2}
	initImage := &explain.Node{Name: "image", Path: "spec.initContainers.image", Depth: 2}
	containers := &explain.Node{Name: "containers", Path: "spec.containers", FieldType: explain.FieldTypeList, Depth: 1, Children: []*explain.Node{image, policy}}
	initContainers := &explain.Node{Name: "initContainers", Path: "spec.initContainers", FieldType: explain.FieldTypeList, Depth: 1, Children: []*explain.Node{initImage}}
	spec := &explain.Node{Name: "spec", Path: "spec", FieldType: explain.FieldTypeObject, Expanded: true, Children: []*explain.Node{containers, initContainers}}
	version := &explain.Node{Name: "version", Path: "version", TypeStr: "image"}
	updated, _ := m.Update(treeLoadedMsg{info: &explain.ResourceInfo{Kind: "Example", Fields: []*explain.Node{spec, version}}})
	return updated.(Model)
}

func searchKey(m Model, key tea.KeyType) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: key})
	return updated.(Model)
}

func searchText(m Model, text string) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: len([]rune(text)) > 1})
	return updated.(Model)
}

func searchPaths(m Model) []string {
	paths := make([]string, 0, len(m.visibleNodes))
	for _, node := range m.visibleNodes {
		paths = append(paths, node.Path)
	}
	return paths
}

func TestSearchSelectionAndRestore(t *testing.T) {
	m := searchKey(searchFixture(t), tea.KeyDown)
	m = searchText(searchText(m, "/"), " IMAGE ")
	want := []string{"spec.containers.image", "spec.containers.imagePullPolicy", "spec.initContainers.image"}
	if got := searchPaths(m); !slices.Equal(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}
	m = searchKey(searchKey(m, tea.KeyEnter), tea.KeyDown)
	if got := m.visibleNodes[m.cursor].Path; got != "spec.containers.imagePullPolicy" {
		t.Fatalf("selected %q after navigating results", got)
	}
	m = searchKey(m, tea.KeyEsc)
	if got := m.visibleNodes[m.cursor].Path; got != "spec.containers" || m.visibleNodes[m.cursor].Expanded {
		t.Fatalf("restored %q, expanded=%v", got, m.visibleNodes[m.cursor].Expanded)
	}
}

func TestSearchInput(t *testing.T) {
	m := searchText(searchText(searchFixture(t), "/"), "containers.image")
	if len(m.visibleNodes) != 0 {
		t.Fatalf("a path-only query matched %v", searchPaths(m))
	}
	m = searchText(searchText(searchKey(m, tea.KeyEsc), "/"), "qQ界")
	m = searchKey(m, tea.KeyBackspace)
	if !strings.Contains(m.View(), "qQ") || strings.Contains(m.View(), "qQ界") {
		t.Fatal("search should show qQ after deleting the pasted final rune")
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("Ctrl+C should quit while typing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("Ctrl+C did not produce QuitMsg")
	}
}

func TestSearchLayoutAndMouse(t *testing.T) {
	m := searchFixture(t)
	update, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 4, Y: 2})
	m = searchText(update.(Model), "image")
	view := m.View()
	for _, text := range []string{"Search", "spec.containers.image", "spec.initContainers.image"} {
		if !strings.Contains(view, text) {
			t.Fatalf("search view does not contain %q:\n%s", text, view)
		}
	}
	update, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 5, Y: 5})
	m = update.(Model)
	if m.visibleNodes[m.cursor].Path != "spec.initContainers.image" {
		t.Fatal("clicking the third result should select it")
	}
	update, _ = m.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
	view = update.(Model).View()
	if !strings.Contains(view, "image") {
		t.Fatalf("the selected property name should remain visible below a narrow path:\n%s", view)
	}
	if height := lipgloss.Height(view); height != 5 {
		t.Fatalf("frame is %d rows high, want 5 so the terminal does not crop the results", height)
	}
}

func TestSearchBatchedShortcut(t *testing.T) {
	for _, shortcut := range []string{"/", "-"} {
		t.Run(shortcut, func(t *testing.T) {
			m := searchFixture(t)
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(shortcut + "image")})
			model := updated.(Model)
			if got := searchPaths(model); len(got) != 3 {
				t.Fatalf("typing %s and the query together returned %v, want three matches", shortcut, got)
			}
		})
	}
}

func TestSearchShortcutShownInHelp(t *testing.T) {
	if !strings.Contains(searchFixture(t).View(), "-/ search") {
		t.Fatal("search shortcut should be visible in the help bar")
	}
}

func TestSearchTextBoxVisibleAndClickable(t *testing.T) {
	m := searchFixture(t)
	if view := m.View(); !strings.Contains(view, "Search: [type here]") {
		t.Fatalf("empty search field should look like a text box:\n%s", view)
	}

	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 4, Y: 2})
	m = searchText(updated.(Model), "image")
	if view := m.View(); !strings.Contains(view, "Search: [image│]") {
		t.Fatalf("focused search field should show the query and caret inside the box:\n%s", view)
	}
}

func TestSearchEditingSurvivesResize(t *testing.T) {
	m := searchText(searchText(searchFixture(t), "/"), "image")
	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 4}, {Width: 20, Height: 24}} {
		updated, _ := m.Update(size)
		m = updated.(Model)
	}
	firstLine := strings.Split(m.View(), "\n")[2]
	if !strings.Contains(firstLine, "age") {
		t.Fatalf("query suffix is missing from the narrow search box: %q", firstLine)
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd != nil || len(updated.(Model).visibleNodes) != 0 {
		t.Fatal("q should extend the query after resizing")
	}
}

func TestSearchNarrowDuplicateContext(t *testing.T) {
	m := searchKey(searchText(searchText(searchFixture(t), "/"), "image"), tea.KeyEnter)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 20, Height: 24})
	m = searchKey(searchKey(updated.(Model), tea.KeyDown), tea.KeyDown)
	if !strings.Contains(m.View(), "init") {
		t.Fatal("narrow layout should expose the selected result's parent path")
	}
}

func TestSearchBorderClickDoesNotFocus(t *testing.T) {
	m := searchFixture(t)
	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 2})
	if updated.(Model).search.editing {
		t.Fatal("clicking the frame border focused the search box")
	}
}

func TestSearchNarrowDetailFitsFrame(t *testing.T) {
	m := searchKey(searchText(searchText(searchFixture(t), "/"), "image"), tea.KeyEnter)
	m.detailLoading = false
	m.setDetailText("FIELD: exampleconfig.spec.template.spec.containers.imagePullPolicy")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 45, Height: 10})
	if width := lipgloss.Width(updated.View()); width != 45 {
		t.Fatalf("long detail expanded the frame to %d columns, want 45", width)
	}
}

func TestSearchDetailRequests(t *testing.T) {
	m := searchFixture(t)
	m = searchKey(searchText(searchText(m, "/"), "image"), tea.KeyEnter)
	m.lastFetchTime = time.Now().Add(time.Second)
	stale := detailLoadedMsg{
		path:       "spec.containers.image",
		generation: m.detailGeneration,
		result:     explain.DetailResult{RawOutput: "stale"},
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("throttling dropped the final selection instead of scheduling it")
	}
	oldDue := detailDueMsg(m.detailGeneration)
	m = searchKey(m, tea.KeyDown)
	if _, cmd = m.Update(oldDue); cmd != nil {
		t.Fatal("superseded detail request must not fetch")
	}
	updated, cmd = m.Update(detailDueMsg(m.detailGeneration))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("latest scheduled detail request did not fetch")
	}
	latest, ok := cmd().(detailLoadedMsg)
	if !ok || latest.path != "spec.initContainers.image" || latest.result.Err != nil {
		t.Fatalf("unexpected detail response: %+v", latest)
	}
	m = searchKey(searchKey(m, tea.KeyUp), tea.KeyUp)
	updated, _ = m.Update(stale)
	m = updated.(Model)
	if !m.detailLoading || m.detailText == "stale" {
		t.Fatal("an old response for the same path replaced the current selection")
	}
	m = searchText(searchText(m, "/"), "missing")
	updated, _ = m.Update(latest)
	m = updated.(Model)
	if m.detailLoading || m.detailText != "" || !strings.Contains(m.View(), "No matching properties") {
		t.Fatal("a response repopulated details after the query returned no matches")
	}
}

package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/irenedo/kubectl-inspect/pkg/explain"
	"github.com/irenedo/kubectl-inspect/pkg/kubectl"
)

// Message types for async operations.
type treeLoadedMsg struct {
	info *explain.ResourceInfo
}

type detailLoadedMsg struct {
	path       string
	generation uint64
	result     explain.DetailResult
}

type detailDueMsg uint64

type errMsg struct {
	err error
}

// modelMutator captures all mutating methods. *Model MUST satisfy this.
// If a mutating method is accidentally given a value receiver, *Model no longer
// satisfies this interface and the code won't compile.
type modelMutator interface {
	rebuildVisible()
	ensureCursorVisible()
	prepareFetchDetail() tea.Cmd
	setDetailText(string)
}

var _ modelMutator = (*Model)(nil)

// Model is the bubbletea model for the TUI.
type Model struct {
	resource     string
	resourceInfo *explain.ResourceInfo
	fetcher      *explain.Fetcher
	executor     kubectl.Executor
	flags        kubectl.Flags

	visibleNodes []*explain.Node
	cursor       int
	treeScroll   int
	search       propertySearch

	detailText       string
	detailLineCount  int
	detailScroll     int
	detailLoading    bool
	lastDetailPath   string
	lastFetchTime    time.Time
	detailGeneration uint64

	copiedPath string

	width     int
	height    int
	leftRatio float64

	focusedPane string // "tree" or "detail"

	err error
}

// NewModel creates a new Model.
func NewModel(resource string, executor kubectl.Executor, flags kubectl.Flags) Model {
	return Model{
		resource:    resource,
		executor:    executor,
		flags:       flags,
		fetcher:     explain.NewFetcher(executor, resource, flags),
		leftRatio:   0.4,
		width:       80,
		height:      24,
		focusedPane: "tree",
	}
}

// Init returns the initial command to load the resource tree.
func (m Model) Init() tea.Cmd {
	return m.loadTreeCmd()
}

func (m Model) loadTreeCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		output, err := m.executor.ExplainRecursive(ctx, m.resource, m.flags)
		if err != nil {
			return errMsg{err: err}
		}
		info, err := explain.ParseRecursive(output)
		if err != nil {
			return errMsg{err: err}
		}
		return treeLoadedMsg{info: info}
	}
}

// setDetailText updates the detail text and caches its line count.
func (m *Model) setDetailText(text string) {
	m.detailText = text
	m.detailLineCount = strings.Count(text, "\n") + 1
}

func (m Model) fetchDetailCmd() tea.Cmd {
	if len(m.visibleNodes) == 0 || m.cursor >= len(m.visibleNodes) {
		return nil
	}
	node := m.visibleNodes[m.cursor]
	path := node.Path
	generation := m.detailGeneration
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result := m.fetcher.FetchDetail(ctx, path)
		return detailLoadedMsg{path: path, generation: generation, result: result}
	}
}

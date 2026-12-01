package tui

import (
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/irenedo/kubectl-inspect/pkg/explain"
	"github.com/mattn/go-runewidth"
)

// Update handles messages and returns the updated model and any commands.
//
// Bubble Tea uses value receivers for Update/View (the Elm Architecture).
// Helper methods that mutate (rebuildVisible, clampCursor, ensureCursorVisible,
// prepareFetchDetail) use pointer receivers and operate on the local copy
// that will be returned. This is intentional.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg)

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
		return m, nil

	case treeLoadedMsg:
		m.resourceInfo = msg.info
		m.visibleNodes = VisibleNodes(msg.info.Fields)
		m.cursor = 0
		m.treeScroll = 0
		if len(m.visibleNodes) > 0 {
			m.detailLoading = true
			m.lastDetailPath = m.visibleNodes[0].Path
		}
		return m, m.fetchDetailCmd()

	case detailDueMsg:
		if uint64(msg) != m.detailGeneration || m.guardTree() {
			return m, nil
		}
		m.lastFetchTime = time.Now()
		return m, m.fetchDetailCmd()

	case detailLoadedMsg:
		if msg.generation == m.detailGeneration && msg.path == m.lastDetailPath {
			m.detailLoading = false
			m.detailScroll = 0
			if msg.result.Err != nil {
				m.setDetailText("Error: " + msg.result.Err.Error())
			} else {
				m.setDetailText(msg.result.RawOutput)
			}
		}
		return m, nil

	case errMsg:
		m.err = msg.err
		return m, nil
	}

	return m, nil
}

const (
	focusedPaneTree   = "tree"
	focusedPaneDetail = "detail"
)

// treeScrollDown increments detailScroll by half the visible height.
func (m *Model) treeScrollDown() {
	if m.detailScroll < m.detailLineCount-1 {
		m.detailScroll++
	}
}

// treeScrollUp decrements detailScroll by half the visible height.
func (m *Model) treeScrollUp() {
	m.detailScroll -= m.contentHeight() / 2
	if m.detailScroll < 0 {
		m.detailScroll = 0
	}
}

// scrollDetailDown increments detailScroll by one line.
func (m *Model) scrollDetailDown() {
	if m.detailScroll < m.detailLineCount-1 {
		m.detailScroll++
	}
}

// scrollDetailUp decrements detailScroll by one line.
func (m *Model) scrollDetailUp() {
	if m.detailScroll > 0 {
		m.detailScroll--
	}
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC {
		return m.handleQuit()
	}
	if m.search.editing {
		return m.handleSearchKey(msg)
	}
	if isSearchShortcut(msg) {
		return m.handleSearchShortcut(msg)
	}
	return m.handleNavigationKey(msg.String())
}

func (m Model) handleNavigationKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "Q":
		return m.handleQuit()

	case "left":
		return m.handleLeft()

	case "right":
		return m.handleRight()

	case "up":
		return m.handleUp()

	case "down":
		return m.handleDown()

	case "tab", "shift+tab":
		return m.handleTab()

	case "enter":
		return m.handleEnter()

	case "esc":
		cmd := m.setSearchQuery("", 0)
		return m, cmd

	case "pgdown", "ctrl+d":
		m.treeScrollDown()
		return m, nil

	case "pgup", "ctrl+u":
		m.treeScrollUp()
		return m, nil
	}

	return m, nil
}

func (m Model) handleQuit() (tea.Model, tea.Cmd) {
	return m, tea.Quit
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	event := tea.MouseEvent(msg)
	switch {
	case event.Action == tea.MouseActionPress && event.Button == tea.MouseButtonLeft:
		return m.handleMouseClick(&event)
	case event.IsWheel():
		m.focusedPane = m.paneForMouse(event.X)
		return m.handleMouseWheel(event.Button)
	}
	return m, nil
}

// paneForMouse returns the pane the mouse is hovering over.
func (m Model) paneForMouse(x int) string {
	leftWidth, _ := m.paneWidths()
	if x <= leftWidth {
		return focusedPaneTree
	}
	return focusedPaneDetail
}

// handleMouseWheel handles scroll wheel events for the focused pane.
func (m Model) handleMouseWheel(button tea.MouseButton) (tea.Model, tea.Cmd) {
	switch button {
	case tea.MouseButtonWheelUp:
		return m.handleWheelUp()
	case tea.MouseButtonWheelDown:
		return m.handleWheelDown()
	}
	return m, nil
}

func (m Model) handleWheelUp() (tea.Model, tea.Cmd) {
	switch m.focusedPane {
	case focusedPaneDetail:
		m.scrollDetailUp()
	case focusedPaneTree:
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
			cmd := m.prepareFetchDetail()
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) handleWheelDown() (tea.Model, tea.Cmd) {
	switch m.focusedPane {
	case focusedPaneDetail:
		m.scrollDetailDown()
	case focusedPaneTree:
		if m.cursor < len(m.visibleNodes)-1 {
			m.cursor++
			m.ensureCursorVisible()
			cmd := m.prepareFetchDetail()
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) handleMouseClick(msg *tea.MouseEvent) (tea.Model, tea.Cmd) {
	if msg.X < 1 || msg.X >= m.width-1 || msg.Y < contentStartRow || msg.Y >= contentStartRow+m.contentHeight() {
		return m, nil
	}

	m.search.editing = false
	if m.paneForMouse(msg.X) == focusedPaneTree {
		if msg.Y < m.treeStartRow() && m.canSearch() {
			m.focusSearch()
			return m, nil
		}
		return m.handleTreeClick(msg.Y, m.treeStartRow())
	}
	m.focusedPane = focusedPaneDetail
	return m, nil
}

func (m Model) handleTreeClick(y, contentStartRow int) (tea.Model, tea.Cmd) {
	m.focusedPane = focusedPaneTree
	clickRow := y - contentStartRow
	visibleIdx := clickRow + m.treeScroll
	if visibleIdx < 0 || visibleIdx >= len(m.visibleNodes) {
		return m, nil
	}

	m.cursor = visibleIdx
	node := m.visibleNodes[m.cursor]

	if node.IsExpandable() && !m.search.active() {
		m.toggleClickExpand(node)
	}

	cmd := m.prepareFetchDetail()
	return m, cmd
}

func (m *Model) toggleClickExpand(node *explain.Node) {
	if node.Expanded {
		CollapseNode(node)
		m.rebuildVisible()
		for i, n := range m.visibleNodes {
			if n == node {
				m.cursor = i
				break
			}
		}
	} else {
		ExpandNode(node)
		m.rebuildVisible()
	}
}

// guardTree returns early if there are no visible nodes or cursor is out of bounds.
func (m Model) guardTree() bool {
	return m.cursor < 0 || m.cursor >= len(m.visibleNodes)
}

// navigateTree returns a detail fetch command.
func (m *Model) navigateTree() tea.Cmd {
	m.ensureCursorVisible()
	return m.prepareFetchDetail()
}

func (m Model) handleUp() (tea.Model, tea.Cmd) {
	if m.focusedPane == focusedPaneDetail {
		m.scrollDetailUp()
		return m, nil
	}
	if m.guardTree() {
		return m, nil
	}
	if m.cursor > 0 {
		m.cursor--
		cmd := m.navigateTree()
		return m, cmd
	}
	return m, nil
}

func (m Model) handleDown() (tea.Model, tea.Cmd) {
	if m.focusedPane == focusedPaneDetail {
		m.scrollDetailDown()
		return m, nil
	}
	if m.guardTree() {
		return m, nil
	}
	if m.cursor < len(m.visibleNodes)-1 {
		m.cursor++
		cmd := m.navigateTree()
		return m, cmd
	}
	return m, nil
}

func (m Model) handleLeft() (tea.Model, tea.Cmd) {
	if m.search.active() || m.guardTree() {
		return m, nil
	}
	node := m.visibleNodes[m.cursor]
	if !node.IsExpandable() {
		if node.Parent != nil {
			return m.collapseParent(node)
		}
		return m, nil
	}
	if node.Expanded {
		CollapseNode(node)
		m.rebuildVisible()
		m.clampCursor()
		m.ensureCursorVisible()
	}
	cmd := m.prepareFetchDetail()
	return m, cmd
}

func (m Model) handleRight() (tea.Model, tea.Cmd) {
	if m.search.active() || m.guardTree() {
		return m, nil
	}
	node := m.visibleNodes[m.cursor]
	if !node.IsExpandable() {
		return m, nil
	}
	if !node.Expanded {
		ExpandNode(node)
		m.rebuildVisible()
		m.ensureCursorVisible()
	}
	cmd := m.prepareFetchDetail()
	return m, cmd
}

func (m Model) handleTab() (tea.Model, tea.Cmd) {
	if m.focusedPane == focusedPaneTree {
		m.focusedPane = focusedPaneDetail
	} else {
		m.focusedPane = focusedPaneTree
	}
	return m, nil
}

func (m Model) collapseParent(node *explain.Node) (tea.Model, tea.Cmd) {
	CollapseNode(node.Parent)
	m.rebuildVisible()
	for i, n := range m.visibleNodes {
		if n == node.Parent {
			m.cursor = i
			break
		}
	}
	m.ensureCursorVisible()
	cmd := m.prepareFetchDetail()
	return m, cmd
}

func (m Model) handleEnter() (tea.Model, tea.Cmd) {
	if len(m.visibleNodes) > 0 && m.cursor < len(m.visibleNodes) {
		node := m.visibleNodes[m.cursor]
		text := node.Path
		if node.TypeStr != "" {
			text += ": [" + node.TypeStr + "]"
		}
		if err := clipboard.WriteAll(text); err == nil {
			m.copiedPath = text
		}
	}
	return m, nil
}

// prepareFetchDetail fetches immediately or schedules the newest selection
// for the end of the throttle interval.
func (m *Model) prepareFetchDetail() tea.Cmd {
	if m.guardTree() {
		return nil
	}
	m.detailGeneration++
	m.detailLoading = true
	m.lastDetailPath = m.visibleNodes[m.cursor].Path
	if delay := 50*time.Millisecond - time.Since(m.lastFetchTime); delay > 0 {
		due := detailDueMsg(m.detailGeneration)
		return tea.Tick(delay, func(time.Time) tea.Msg { return due })
	}
	m.lastFetchTime = time.Now()
	return m.fetchDetailCmd()
}

func (m *Model) clearDetail() {
	m.detailGeneration++
	m.lastDetailPath = ""
	m.detailLoading = false
	m.detailScroll = 0
	m.setDetailText("")
}

func (m *Model) rebuildVisible() {
	if m.resourceInfo != nil {
		m.visibleNodes = matchingNodes(m.resourceInfo.Fields, m.search.query)
	}
}

func (m *Model) clampCursor() {
	if m.cursor >= len(m.visibleNodes) {
		m.cursor = len(m.visibleNodes) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *Model) ensureCursorVisible() {
	visibleHeight := m.contentHeight() - m.searchRows()
	if visibleHeight <= 0 {
		return
	}
	if m.cursor < m.treeScroll {
		m.treeScroll = m.cursor
	}
	if m.cursor >= m.treeScroll+visibleHeight {
		m.treeScroll = m.cursor - visibleHeight + 1
	}
}

func (m Model) contentHeight() int {
	return max(m.height-m.visibleHelpRows()-3, 1)
}

func (m Model) visibleHelpRows() int {
	// Prefer two content rows (search and a result) over help in small windows.
	return min(m.helpHeight(), max(m.height-5, 0))
}

// helpHeight returns the number of lines the help bar takes at the current content width.
// The help bar width equals the frame width minus 2 (left+right border chars).
func (m Model) helpHeight() int {
	w := m.width - 2
	if w <= 0 {
		return 1
	}
	help := plainHelpText()
	return max((runewidth.StringWidth(help)+w-1)/w, 1)
}

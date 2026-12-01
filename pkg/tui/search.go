package tui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/irenedo/kubectl-inspect/pkg/explain"
)

type propertySearch struct {
	query       string
	caret       int // byte offset at a UTF-8 rune boundary
	editing     bool
	savedCursor int
	savedScroll int
}

func (s propertySearch) active() bool {
	return strings.TrimSpace(s.query) != ""
}

func (m Model) canSearch() bool {
	return m.resourceInfo != nil && m.err == nil && m.searchRows() > 0
}

func (m *Model) focusSearch() {
	m.search.editing = true
	m.focusedPane = focusedPaneTree
}

func isSearchShortcut(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyRunes && !msg.Paste && len(msg.Runes) > 0 && (msg.Runes[0] == '-' || msg.Runes[0] == '/')
}

func (m Model) handleSearchShortcut(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if !m.canSearch() {
		return m, nil
	}
	m.focusSearch()
	msg.Runes = msg.Runes[1:]
	if len(msg.Runes) == 0 {
		return m, nil
	}
	cmd := m.editSearchQuery(msg)
	return m, cmd
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter, tea.KeyTab, tea.KeyShiftTab:
		m.search.editing = false
		m.focusedPane = focusedPaneTree
		return m, nil
	case tea.KeyEsc:
		m.search.editing = false
		cmd := m.setSearchQuery("", 0)
		return m, cmd
	}
	cmd := m.editSearchQuery(msg)
	return m, cmd
}

func (m *Model) editSearchQuery(msg tea.KeyMsg) tea.Cmd {
	query, caret := m.search.query, m.search.caret
	_, previous := utf8.DecodeLastRuneInString(query[:caret])
	_, next := utf8.DecodeRuneInString(query[caret:])
	switch msg.Type {
	case tea.KeyLeft:
		m.search.caret -= previous
	case tea.KeyRight:
		m.search.caret += next
	case tea.KeyHome:
		m.search.caret = 0
	case tea.KeyEnd:
		m.search.caret = len(query)
	case tea.KeyBackspace:
		return m.setSearchQuery(query[:caret-previous]+query[caret:], caret-previous)
	case tea.KeyDelete:
		return m.setSearchQuery(query[:caret]+query[caret+next:], caret)
	case tea.KeySpace:
		return m.setSearchQuery(query[:caret]+" "+query[caret:], caret+1)
	case tea.KeyRunes:
		text := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return ' '
			}
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, string(msg.Runes))
		return m.setSearchQuery(query[:caret]+text+query[caret:], caret+len(text))
	}
	return nil
}

func (m *Model) setSearchQuery(query string, caret int) tea.Cmd {
	wasActive := m.search.active()
	m.search.query, m.search.caret = query, caret
	if !wasActive && !m.search.active() {
		return nil
	}

	var selected *explain.Node
	if !m.guardTree() {
		selected = m.visibleNodes[m.cursor]
	}
	m.rebuildVisible()
	m.selectSearchResult(wasActive, selected)
	if m.guardTree() {
		m.clearDetail()
		return nil
	}
	if !m.search.active() || m.visibleNodes[m.cursor] != selected {
		return m.prepareFetchDetail()
	}
	return nil
}

func (m *Model) selectSearchResult(wasActive bool, selected *explain.Node) {
	switch {
	case !m.search.active():
		m.cursor, m.treeScroll = m.search.savedCursor, m.search.savedScroll
		m.focusedPane = focusedPaneTree
	case !wasActive:
		m.search.savedCursor, m.search.savedScroll = m.cursor, m.treeScroll
		m.cursor, m.treeScroll = 0, 0
	default:
		index := slices.Index(m.visibleNodes, selected)
		if index < 0 {
			m.treeScroll = 0
		}
		m.cursor = max(index, 0)
	}
	m.clampCursor()
	m.ensureCursorVisible()
}

package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/irenedo/kubectl-inspect/pkg/explain"
	"github.com/irenedo/kubectl-inspect/pkg/kubectl"
)

var (
	borderStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62"))
	titleBarStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("62")).
			Align(lipgloss.Center)
	helpBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("245")).
			Align(lipgloss.Center)
	helpKeyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")).
			Bold(true)
	helpSepStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))
	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)
	separatorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("62"))
)

const contentStartRow = 2 // top border and title

// View renders the TUI.
func (m Model) View() string {
	if m.err != nil {
		return m.renderError()
	}
	if m.resourceInfo == nil {
		return m.renderLoading()
	}
	return m.renderNormal()
}

func (m Model) renderError() string {
	errText := m.err.Error()

	var notFound *kubectl.NotFoundError
	var execErr *kubectl.ExecError
	switch {
	case errors.As(m.err, &notFound):
		errText = "kubectl not found in PATH. Please install kubectl."
	case errors.As(m.err, &execErr):
		errText = execErr.FriendlyMessage()
	}

	msg := errorStyle.Render(fmt.Sprintf("Error: %s", errText))
	return borderStyle.Width(m.width - 2).Height(m.height - 2).Render(
		centerText(msg, m.width-4, max(m.height-4, 1)),
	)
}

func (m Model) renderLoading() string {
	msg := "Loading..."
	if m.width > 35 {
		msg += " (this may take a moment for large CRDs)"
	}
	return borderStyle.Width(m.width - 2).Height(m.height - 2).Render(
		centerText(msg, m.width-4, max(m.height-4, 1)),
	)
}

func (m Model) renderNormal() string {
	innerWidth := max(m.width-2, 3) // at least one cell per pane and the separator

	// Top title bar: Kind + API group/version (+ copied feedback)
	titleText := fmt.Sprintf(" %s (%s) ", m.resourceInfo.Kind, m.resourceInfo.APIVersion())
	if m.copiedPath != "" {
		titleText = fmt.Sprintf(" %s (%s)  Copied: %s ", m.resourceInfo.Kind, m.resourceInfo.APIVersion(), m.copiedPath)
	}
	titleBar := titleBarStyle.Width(innerWidth).Render(runewidth.Truncate(titleText, innerWidth, ""))

	// Content area height: total - topBorder(1) - titleBar(1) - helpBar - bottomBorder(1)
	contentHeight := m.contentHeight()
	leftWidth, rightWidth := m.paneWidths()

	leftPane := m.renderTreePane(leftWidth, contentHeight)
	rightPane := m.renderDetailPane(rightWidth, contentHeight)
	sep := m.renderSeparator(contentHeight)

	content := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, sep, rightPane)

	rows := []string{titleBar, content}
	if helpRows := m.visibleHelpRows(); helpRows > 0 {
		help := lipgloss.NewStyle().Height(helpRows).MaxHeight(helpRows).Render(m.renderHelpBar(innerWidth))
		rows = append(rows, help)
	}
	return borderStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

func (m Model) paneWidths() (left, right int) {
	available := max(m.width-3, 2) // two borders and the separator
	left = max(int(float64(available)*m.leftRatio), 1)
	return left, available - left
}

func (m Model) searchRows() int {
	if m.contentHeight() > 1 {
		return 1
	}
	return 0
}

func (m Model) treeStartRow() int {
	return contentStartRow + m.searchRows()
}

func (m Model) renderHelpBar(width int) string {
	return helpBarStyle.Width(width).Render(formatHelp())
}

// helpKey is a single keybinding entry shown in the help bar.
type helpKey struct {
	key  string
	desc string
}

// helpKeys is the single source of truth for the help bar entries,
// shared by the styled bar and the width calculation.
var helpKeys = []helpKey{
	{"-/", "search"},
	{"↑/↓", "navigate"},
	{"←/→", "expand/collapse"},
	{"Tab", "focus pane"},
	{"Enter", "copy path"},
	{"PgUp/PgDn", "scroll detail"},
	{"q/Q", "quit"},
}

func formatHelp() string {
	sep := helpSepStyle.Render(" • ")
	parts := make([]string, len(helpKeys))
	for i, k := range helpKeys {
		parts[i] = helpKeyStyle.Render(k.key) + " " + k.desc
	}
	return strings.Join(parts, sep)
}

// plainHelpText returns the help text without any lipgloss styling,
// for use in layout calculations where ANSI codes would skew width.
func plainHelpText() string {
	parts := make([]string, len(helpKeys))
	for i, k := range helpKeys {
		parts[i] = k.key + " " + k.desc
	}
	return strings.Join(parts, " • ")
}

func (m Model) renderTreePane(width, height int) string {
	lines := make([]string, 0, height)
	searchRows := m.searchRows()
	if searchRows > 0 {
		lines = append(lines, m.renderSearchBox(width))
	}
	if m.search.active() && len(m.visibleNodes) == 0 {
		lines = append(lines, truncateOrPad("No matching properties", width))
	}

	// Visible nodes in viewport
	endIdx := min(m.treeScroll+height-searchRows, len(m.visibleNodes))

	for i := m.treeScroll; i < endIdx; i++ {
		node := m.visibleNodes[i]
		isSelected := i == m.cursor
		line := m.renderTreeRow(node, isSelected, width)
		lines = append(lines, line)
	}

	// Pad remaining lines
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderSearchBox(width int) string {
	query := m.search.query
	if !m.search.editing && query == "" {
		hint := "Search: [type here]"
		if width < len(hint) {
			hint = "Search: [ ]"
		}
		return typeStyle.Render(truncateOrPad(hint, width))
	}
	label := "Search: "
	if width < len(label)+6 {
		label = ""
	}
	if !m.search.editing {
		return truncateOrPad(label+"["+query+"]", width)
	}
	prefix, suffix := query[:m.search.caret], query[m.search.caret:]
	start := max(runewidth.StringWidth(prefix)-(width-len(label)-3), 0)
	text := label + "[" + runewidth.TruncateLeft(prefix, start, "") + "│" + suffix + "]"
	return selectedStyle.Render(truncateOrPad(text, width))
}

func (m Model) renderTreeRow(node *explain.Node, selected bool, width int) string {
	if !m.search.active() {
		return FormatTreeLine(node, selected, width)
	}
	path := node.Path
	if pathWidth := runewidth.StringWidth(path); pathWidth > width {
		path = runewidth.TruncateLeft(path, pathWidth-width+1, "…")
	}
	line := truncateOrPad(path, width)
	if selected {
		return selectedStyle.Render(line)
	}
	return line
}

func (m Model) renderDetailPane(width, height int) string {
	paneStyle := lipgloss.NewStyle().MaxWidth(width)
	if !m.search.active() || m.guardTree() || height < 2 {
		return paneStyle.Render(RenderDetail(m.detailText, m.detailLoading, m.detailScroll, m.detailLineCount, width, height))
	}
	// Narrow results can look identical when their parent paths are truncated.
	path := paneStyle.Width(width).MaxHeight(height - 1).Render(m.visibleNodes[m.cursor].Path)
	detail := RenderDetail(m.detailText, m.detailLoading, m.detailScroll, m.detailLineCount, width, height-lipgloss.Height(path))
	return lipgloss.JoinVertical(lipgloss.Left, path, paneStyle.Render(detail))
}

func (m Model) renderSeparator(height int) string {
	lines := make([]string, height)
	for i := range lines {
		lines[i] = "│"
	}
	return separatorStyle.Render(strings.Join(lines, "\n"))
}

func truncateOrPad(s string, width int) string {
	visible := runewidth.StringWidth(s)
	if visible > width {
		return runewidth.Truncate(s, width, "")
	}
	return s + strings.Repeat(" ", width-visible)
}

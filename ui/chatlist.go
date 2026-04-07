package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

type ChatItem struct {
	ID          int
	Index       int // index into the full chats slice
	Name        string
	Preview     string
	Time        string
	IsFromMe    bool
	ServiceName string
	Unread      bool
}

type ChatListModel struct {
	Items        []ChatItem
	Cursor       int
	Selected     int
	Height       int
	Offset       int
	Title        string // "Favorites", "Contacts", "All"
	SidebarWidth int
}

func NewChatList() ChatListModel {
	return ChatListModel{
		Selected:     -1,
		Title:        "Favorites",
		SidebarWidth: ChatListWidth,
	}
}

func (m ChatListModel) Update(msg tea.Msg) (ChatListModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
				if m.Cursor < m.Offset {
					m.Offset = m.Cursor
				}
			}
		case "down", "j":
			if m.Cursor < len(m.Items)-1 {
				m.Cursor++
				visible := m.visibleCount()
				if m.Cursor >= m.Offset+visible {
					m.Offset = m.Cursor - visible + 1
				}
			}
		case "enter", "right":
			if len(m.Items) > 0 {
				m.Selected = m.Cursor
			}
		}
	}
	return m, nil
}

func (m ChatListModel) visibleCount() int {
	if m.Height <= 3 {
		return 5
	}
	return m.Height - 3 // header(2 lines) + separator(1 line)
}

func (m ChatListModel) View() string {
	w := m.SidebarWidth
	if w < 16 {
		w = 16
	}

	if len(m.Items) == 0 {
		return ChatListPane.Width(w).Height(m.Height).Render(
			Header.Width(w-2).Render(m.Title) + "\n" +
				HelpText.Render("\n  No conversations"),
		)
	}

	var b strings.Builder
	b.WriteString(Header.Width(w - 2).Render(m.Title))
	b.WriteString("\n")

	visible := m.visibleCount()
	end := m.Offset + visible
	if end > len(m.Items) {
		end = len(m.Items)
	}

	for i := m.Offset; i < end; i++ {
		item := m.Items[i]

		timeLen := runewidth.StringWidth(item.Time)
		// Width(w-2) with PaddingLeft(1)+PaddingRight(1) = content area w-4
		// Content: prefix(2) + name(nameMax) + space(1) + time(timeLen)
		nameMax := w - 7 - timeLen
		if nameMax < 4 {
			nameMax = 4
		}
		name := truncate(item.Name, nameMax)

		// Pad name to nameMax cells using actual display width
		pad := nameMax - runewidth.StringWidth(name)
		if pad < 0 {
			pad = 0
		}
		nameField := name + strings.Repeat(" ", pad) + " " + item.Time

		if i == m.Cursor {
			prefix := "  "
			if item.Unread {
				prefix = "· "
			}
			b.WriteString(ChatItemSelected.Width(w - 2).Render(prefix + nameField))
		} else if item.Unread {
			prefix := UnreadDot.Render("·") + " "
			b.WriteString(ChatItemNormal.Width(w - 2).Render(prefix + nameField))
		} else {
			b.WriteString(ChatItemNormal.Width(w - 2).Render("  " + nameField))
		}
		b.WriteString("\n")
	}

	return ChatListPane.Width(w).Height(m.Height).Render(b.String())
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\n", " ")
	if runewidth.StringWidth(s) <= max {
		return s
	}
	return runewidth.Truncate(s, max, "…")
}

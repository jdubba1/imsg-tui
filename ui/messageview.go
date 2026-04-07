package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

type ReactionItem struct {
	Verb     string // "liked", "loved", "emphasized", etc.
	Who      string // resolved name or "You"
}

type MessageItem struct {
	Text       string
	IsFromMe   bool
	Timestamp  time.Time
	HasAttach  bool
	AttachType string
	Sending    bool
	Reactions  []ReactionItem
}

type MessageViewModel struct {
	Messages  []MessageItem
	ChatName  string
	HelpText_ string // right-aligned help in header
	Width     int
	Height    int
	Offset    int // scroll offset from bottom
}

func NewMessageView() MessageViewModel {
	return MessageViewModel{}
}

func (m MessageViewModel) View() string {
	if m.ChatName == "" {
		return HelpText.
			Width(m.Width).
			Height(m.Height).
			Render("\n\n\n  Select a conversation\n  to start messaging")
	}

	var b strings.Builder

	// Build header with chat name on left and help text on right
	// Header has PaddingLeft(1), so usable content width = Width - 2 - 1
	headerContent := m.ChatName
	if m.HelpText_ != "" {
		nameLen := runewidth.StringWidth(m.ChatName)
		helpLen := runewidth.StringWidth(m.HelpText_)
		avail := m.Width - 3 // -2 for Width param, -1 for PaddingLeft
		gap := avail - nameLen - helpLen
		if gap > 0 {
			styledHelp := MessageTimestamp.Render(m.HelpText_)
			headerContent = m.ChatName + strings.Repeat(" ", gap) + styledHelp
		}
	}
	header := Header.Width(m.Width - 2).Render(headerContent)
	b.WriteString(header)
	b.WriteString("\n")

	availHeight := m.Height - 2

	// Build message lines
	var lines []string
	var lastDate string

	for _, msg := range m.Messages {
		// Date separator
		dateStr := msg.Timestamp.Format("Mon, Jan 2")
		if dateStr != lastDate && !msg.Timestamp.IsZero() {
			lastDate = dateStr
			lines = append(lines, "")
			lines = append(lines, DateSeparator.Render(dateStr+" ───"))
		}

		timeStr := msg.Timestamp.Format("3:04pm")

		var content string
		if msg.HasAttach && msg.Text == "" {
			content = fmt.Sprintf("[%s]", msg.AttachType)
		} else if msg.HasAttach {
			content = fmt.Sprintf("%s [%s]", msg.Text, msg.AttachType)
		} else {
			content = msg.Text
		}

		// Wrap long messages
		maxWidth := m.Width - 12 // 8 for ts col + 2 for prefix + 2 margin
		if maxWidth < 20 {
			maxWidth = 20
		}
		wrapped := wrapText(content, maxWidth)
		wrappedLines := strings.Split(wrapped, "\n")

		// Timestamp column: "10:31am " = 8 chars
		tsCol := MessageTimestamp.Width(8).Render(timeStr)
		pad := strings.Repeat(" ", 8)

		for i, line := range wrappedLines {
			if i == 0 {
				if msg.Sending {
					lines = append(lines, SendingIndicator.Width(8).Render("sending")+SentPrefix.Render("→ ")+SentText.Render(line))
				} else if msg.IsFromMe {
					lines = append(lines, tsCol+SentPrefix.Render("→ ")+SentText.Render(line))
				} else {
					lines = append(lines, tsCol+RecvPrefix.Render("← ")+RecvText.Render(line))
				}
			} else if msg.IsFromMe {
				lines = append(lines, pad+"  "+SentText.Render(line))
			} else {
				lines = append(lines, pad+"  "+RecvText.Render(line))
			}
		}

		// Render reactions inline
		if len(msg.Reactions) > 0 {
			var parts []string
			for _, r := range msg.Reactions {
				parts = append(parts, r.Who+" "+r.Verb)
			}
			reactStr := ReactionText.Render(pad + "  " + strings.Join(parts, ", "))
			lines = append(lines, reactStr)
		}
	}

	// Show only what fits, anchored to bottom
	if len(lines) > availHeight {
		start := len(lines) - availHeight - m.Offset
		if start < 0 {
			start = 0
		}
		end := start + availHeight
		if end > len(lines) {
			end = len(lines)
		}
		lines = lines[start:end]
	}

	for _, line := range lines {
		b.WriteString(line)
		b.WriteString("\n")
	}

	// Pad remaining height
	rendered := b.String()
	renderedLines := strings.Count(rendered, "\n")
	for i := renderedLines; i < m.Height; i++ {
		rendered += "\n"
	}

	return rendered
}

func wrapText(text string, width int) string {
	if width <= 0 || len(text) == 0 {
		return text
	}
	var result strings.Builder
	for _, line := range strings.Split(text, "\n") {
		runes := []rune(line)
		for runewidth.StringWidth(string(runes)) > width {
			// Find a cut point that fits within width
			cut := 0
			w := 0
			for i, r := range runes {
				rw := runewidth.RuneWidth(r)
				if w+rw > width {
					break
				}
				w += rw
				cut = i + 1
			}
			if cut == 0 {
				cut = 1 // always make progress
			}
			// Prefer breaking at a space
			for i := cut; i > cut/2; i-- {
				if runes[i-1] == ' ' {
					cut = i
					break
				}
			}
			result.WriteString(string(runes[:cut]))
			result.WriteString("\n")
			runes = runes[cut:]
			if len(runes) > 0 && runes[0] == ' ' {
				runes = runes[1:]
			}
		}
		result.WriteString(string(runes))
		result.WriteString("\n")
	}
	s := result.String()
	return strings.TrimRight(s, "\n")
}

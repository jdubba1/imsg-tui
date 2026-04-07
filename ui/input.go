package ui

import (
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

type InputModel struct {
	TextInput textinput.Model
	Width     int
}

func NewInput() InputModel {
	ti := textinput.New()
	ti.Placeholder = "iMessage"
	ti.CharLimit = 2000
	return InputModel{TextInput: ti}
}

func (m InputModel) Update(msg tea.Msg) (InputModel, tea.Cmd) {
	var cmd tea.Cmd
	m.TextInput, cmd = m.TextInput.Update(msg)
	return m, cmd
}

// SetWidth updates the input's outer width and also propagates an inner
// width to the underlying textinput so it can horizontally scroll long
// content instead of overflowing past the right edge.
func (m *InputModel) SetWidth(w int) {
	m.Width = w
	inner := w - 4 // InputBar padding(1) + prompt(2) + cursor margin(1)
	if inner < 1 {
		inner = 1
	}
	m.TextInput.Width = inner
}

func (m InputModel) View() string {
	// Truncate raw view to content area to prevent lipgloss from wrapping
	raw := m.TextInput.View()
	contentMax := m.Width - 1 // subtract PaddingLeft(1)
	raw = ansiTruncate(raw, contentMax)

	return InputBar.Width(m.Width).Render(raw)
}

// ansiTruncate truncates a string with ANSI escapes to maxWidth visible cells,
// correctly handling multi-byte UTF-8 and wide characters (emoji, CJK).
func ansiTruncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	var out []byte
	visible := 0
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			// Copy entire escape sequence
			j := i
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				j++ // include 'm'
			}
			out = append(out, s[i:j]...)
			i = j
		} else {
			r, size := utf8.DecodeRune([]byte(s[i:]))
			w := runewidth.RuneWidth(r)
			if visible+w > maxWidth {
				break
			}
			out = append(out, s[i:i+size]...)
			visible += w
			i += size
		}
	}
	return string(out)
}

func (m *InputModel) Focus() {
	m.TextInput.Focus()
}

func (m *InputModel) Blur() {
	m.TextInput.Blur()
}

func (m *InputModel) Value() string {
	return m.TextInput.Value()
}

func (m *InputModel) Reset() {
	m.TextInput.Reset()
}

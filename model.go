package main

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jdubba1/imsg-tui/ui"
)

type focus int

const (
	focusChatList focus = iota
	focusInput
)

type chatFilter int

const (
	filterFavorites chatFilter = iota
	filterContacts
	filterAll
)

type Config struct {
	MessageLimit         int
	PollInterval         time.Duration
	Favorites            []string
	OpenTo               string
	SidebarWidth         int
	Placeholder          string
	SentColor            string
	RecvColor            string
	PollSeconds          int
	ShowHelp             bool
	ExperimentalMarkRead bool
	Demo                 bool
}

func DefaultConfig() Config {
	return Config{
		MessageLimit: 50,
		PollInterval: 3 * time.Second,
		SidebarWidth: 22,
		Placeholder:  "message",
		PollSeconds:  3,
	}
}

type Model struct {
	chatList    ui.ChatListModel
	messageView ui.MessageViewModel
	input       ui.InputModel

	chats    []Chat
	messages map[int][]Message // chatID -> messages
	db       *DB
	contacts *ContactStore
	config   Config

	focus         focus
	filter        chatFilter
	statusMsg     string
	statusClear   time.Time
	pollDot       bool
	showHelp      bool
	sidebarWidth  int
	unread        map[int]bool   // chatID -> has unread
	drafts        map[int]string // chatID -> unsent input text
	activeChatID  int            // chat ID currently being viewed
	width         int
	height        int
	quitting      bool
}

// Messages
type pollTickMsg time.Time
type newMessagesMsg struct {
	msgs map[int][]Message
}
type chatsFetchedMsg struct {
	chats []Chat
	err   error
}
type messagesFetchedMsg struct {
	chatID int
	msgs   []Message
	err    error
}
type sendResultMsg struct {
	err error
}
type clearStatusMsg struct{}
type clearPollDotMsg struct{}
type markReadResultMsg struct{ err error }

func NewModel(db *DB, contacts *ContactStore, config Config) Model {
	if config.PollSeconds > 0 {
		config.PollInterval = time.Duration(config.PollSeconds) * time.Second
	}
	if config.SidebarWidth == 0 {
		config.SidebarWidth = 22
	}

	input := ui.NewInput()
	input.TextInput.Placeholder = config.Placeholder

	// Apply custom colors
	if config.SentColor != "" {
		ui.SentPrefix = ui.SentPrefix.Foreground(lipgloss.Color(config.SentColor))
		ui.SentText = ui.SentText.Foreground(lipgloss.Color(config.SentColor))
	}
	if config.RecvColor != "" {
		ui.RecvPrefix = ui.RecvPrefix.Foreground(lipgloss.Color(config.RecvColor))
		ui.RecvText = ui.RecvText.Foreground(lipgloss.Color(config.RecvColor))
	}

	cl := ui.NewChatList()
	cl.SidebarWidth = config.SidebarWidth

	m := Model{
		chatList:     cl,
		messageView:  ui.NewMessageView(),
		input:        input,
		messages:     make(map[int][]Message),
		db:           db,
		contacts:     contacts,
		config:       config,
		focus:        focusChatList,
		filter:       filterFavorites,
		showHelp:     config.ShowHelp,
		sidebarWidth: config.SidebarWidth,
		unread:       make(map[int]bool),
		drafts:       make(map[int]string),
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.fetchChats(),
		m.pollTick(),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		sw := m.sidebarWidth
		m.chatList.Height = m.height - 2
		m.messageView.Width = m.width - sw - 1
		m.messageView.Height = m.height - 4
		m.input.SetWidth(m.width - sw - 1)
		return m, nil

	case tea.MouseMsg:
		// Scroll wheel
		if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
			delta := 3
			if msg.X < m.sidebarWidth {
				// Scroll chat list
				if msg.Button == tea.MouseButtonWheelUp {
					m.chatList.Offset -= delta
					if m.chatList.Offset < 0 {
						m.chatList.Offset = 0
					}
				} else {
					maxOffset := len(m.chatList.Items) - (m.chatList.Height - 3)
					if maxOffset < 0 {
						maxOffset = 0
					}
					m.chatList.Offset += delta
					if m.chatList.Offset > maxOffset {
						m.chatList.Offset = maxOffset
					}
				}
			} else {
				// Scroll message view
				if msg.Button == tea.MouseButtonWheelUp {
					m.messageView.Offset += delta
					if max := len(m.messageView.Messages) - 1; m.messageView.Offset > max {
						if max < 0 {
							max = 0
						}
						m.messageView.Offset = max
					}
				} else {
					m.messageView.Offset -= delta
					if m.messageView.Offset < 0 {
						m.messageView.Offset = 0
					}
				}
			}
			return m, nil
		}

		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionRelease {
			// Click in left pane?
			if msg.X < m.sidebarWidth {
				// Row 0 is header, row 1 is border, items start at row 2
				row := msg.Y - 2 + m.chatList.Offset
				if row >= 0 && row < len(m.chatList.Items) {
					return m, m.openChat(row)
				}
			}
		}

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "q":
			if m.focus == focusChatList {
				m.quitting = true
				return m, tea.Quit
			}
		case "tab":
			if m.focus == focusChatList {
				m.focus = focusInput
				m.input.Focus()
			} else {
				m.focus = focusChatList
				m.input.Blur()
			}
			return m, nil
		case "esc", "left":
			if m.focus == focusInput {
				m.focus = focusChatList
				m.input.Blur()
				return m, nil
			}
		case "up":
			if m.focus == focusInput {
				return m, m.selectAdjacentChat(-1)
			}
		case "down":
			if m.focus == focusInput {
				return m, m.selectAdjacentChat(1)
			}
		case "enter":
			if m.focus == focusInput && m.input.Value() != "" && m.chatList.Selected >= 0 {
				text := m.input.Value()
				// Optimistic: show message immediately
				m.messageView.Messages = append(m.messageView.Messages, ui.MessageItem{
					Text:     text,
					IsFromMe: true,
					Sending:  true,
				})
				m.input.Reset()
				delete(m.drafts, m.activeChatID)
				chatIdx := m.chatList.Items[m.chatList.Selected].Index
				recipient := m.chats[chatIdx].ChatIdentifier
				if m.config.Demo {
					chatID := m.activeChatID
					db := m.db
					return m, func() tea.Msg {
						err := db.InsertDemoOutgoing(chatID, text)
						return sendResultMsg{err: err}
					}
				}
				return m, func() tea.Msg {
					err := SendMessage(recipient, text)
					return sendResultMsg{err: err}
				}
			}
		case "h":
			if m.focus == focusChatList {
				m.showHelp = !m.showHelp
				return m, nil
			}
		case "1":
			if m.focus == focusChatList {
				m.filter = filterFavorites
				m.chatList.Title = "Favorites"
				m.setSidebarWidth(m.config.SidebarWidth)
				m.chatList.Items = m.chatsToItems()
				m.chatList.Cursor = 0
				m.chatList.Offset = 0
				return m, nil
			}
		case "2":
			if m.focus == focusChatList {
				m.filter = filterContacts
				m.chatList.Title = "Contacts"
				m.setSidebarWidth(m.config.SidebarWidth + 8)
				m.chatList.Items = m.chatsToItems()
				m.chatList.Cursor = 0
				m.chatList.Offset = 0
				return m, nil
			}
		case "3":
			if m.focus == focusChatList {
				m.filter = filterAll
				m.chatList.Title = "All"
				m.setSidebarWidth(m.config.SidebarWidth + 8)
				m.chatList.Items = m.chatsToItems()
				m.chatList.Cursor = 0
				m.chatList.Offset = 0
				return m, nil
			}
		}

		if m.focus == focusChatList {
			oldSelected := m.chatList.Selected
			var cmd tea.Cmd
			m.chatList, cmd = m.chatList.Update(msg)
			cmds = append(cmds, cmd)

			if m.chatList.Selected != oldSelected && m.chatList.Selected >= 0 {
				cmds = append(cmds, m.openChat(m.chatList.Selected))
			}
		} else if m.focus == focusInput {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			cmds = append(cmds, cmd)
		}

	case chatsFetchedMsg:
		if msg.err != nil {
			m.setStatus("Error loading chats: " + msg.err.Error())
		} else {
			m.chats = msg.chats
			m.chatList.Items = m.chatsToItems()

			// Auto-open on first load
			if m.chatList.Selected < 0 && len(m.chatList.Items) > 0 {
				target := 0 // default: most recent
				if m.config.OpenTo != "" {
					openLower := strings.ToLower(m.config.OpenTo)
					for i, item := range m.chatList.Items {
						if strings.Contains(strings.ToLower(item.Name), openLower) {
							target = i
							break
						}
					}
				}
				cmds = append(cmds, m.openChat(target))
			} else if m.activeChatID != 0 {
				// Restore selection to the active chat after rebuild
				for i, item := range m.chatList.Items {
					if item.ID == m.activeChatID {
						m.chatList.Cursor = i
						m.chatList.Selected = i
						break
					}
				}
			}
		}

	case messagesFetchedMsg:
		if msg.err != nil {
			m.setStatus("Error loading messages: " + msg.err.Error())
		} else {
			m.messages[msg.chatID] = msg.msgs

			// Only update view if this is still the active chat
			if msg.chatID == m.activeChatID {
				items := m.messagesToItems(msg.msgs)

				// Preserve optimistic "sending" messages, but drop any
				// whose text now appears in the real fetched messages
				realTexts := make(map[string]bool)
				for _, item := range items {
					if item.IsFromMe {
						realTexts[item.Text] = true
					}
				}
				for _, existing := range m.messageView.Messages {
					if existing.Sending && !realTexts[existing.Text] {
						items = append(items, existing)
					}
				}

				m.messageView.Messages = items
				m.messageView.Offset = 0
			}
		}

	case sendResultMsg:
		if msg.err != nil {
			m.setStatus("Send failed: " + msg.err.Error())
			// Remove optimistic message
			filtered := m.messageView.Messages[:0]
			for _, item := range m.messageView.Messages {
				if !item.Sending {
					filtered = append(filtered, item)
				}
			}
			m.messageView.Messages = filtered
		} else {
			// Poll with retries until message appears in DB
			if m.activeChatID != 0 {
				cmds = append(cmds, m.waitForSentMessage(m.activeChatID))
			}
		}

	case pollTickMsg:
		m.pollDot = true
		cmds = append(cmds, m.pollTick())
		cmds = append(cmds, m.pollNewMessages())
		cmds = append(cmds, tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
			return clearPollDotMsg{}
		}))

	case clearPollDotMsg:
		m.pollDot = false

	case newMessagesMsg:
		if len(msg.msgs) > 0 {
			for chatID, newMsgs := range msg.msgs {
				existing := m.messages[chatID]
				m.messages[chatID] = append(existing, newMsgs...)

				// Mark as unread if incoming and not the active chat
				for _, nm := range newMsgs {
					if !nm.IsFromMe && chatID != m.activeChatID {
						m.unread[chatID] = true
					}
				}

				if m.activeChatID == chatID {
					m.messageView.Messages = m.messagesToItems(m.messages[chatID])
				}
			}
			cmds = append(cmds, m.fetchChats())
		}

	case markReadResultMsg:
		if msg.err != nil {
			m.setStatus("mark-read: " + msg.err.Error())
		}

	case clearStatusMsg:
		if time.Now().After(m.statusClear) {
			m.statusMsg = ""
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	if m.quitting {
		return ""
	}

	if m.width == 0 {
		return "Loading..."
	}

	// Build help text for header
	dot := " "
	if m.pollDot {
		dot = "·"
	}
	if m.statusMsg != "" {
		m.messageView.HelpText_ = m.statusMsg
	} else if m.showHelp {
		m.messageView.HelpText_ = dot + " ↑↓←→  1/2/3  h  q"
	} else {
		m.messageView.HelpText_ = dot
	}

	left := m.chatList.View()

	right := m.messageView.View()
	if m.chatList.Selected >= 0 {
		right += m.input.View()
	}

	return lipglossJoinHorizontal(left, right)
}

func lipglossJoinHorizontal(left, right string) string {
	leftLines := splitLines(left)
	rightLines := splitLines(right)

	max := len(leftLines)
	if len(rightLines) > max {
		max = len(rightLines)
	}

	var result string
	for i := 0; i < max; i++ {
		l := ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := ""
		if i < len(rightLines) {
			r = rightLines[i]
		}
		result += l + r + "\n"
	}
	return result
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// Command factories

func (m *Model) fetchChats() tea.Cmd {
	return func() tea.Msg {
		chats, err := m.db.FetchChats()
		return chatsFetchedMsg{chats: chats, err: err}
	}
}

func (m *Model) selectAdjacentChat(delta int) tea.Cmd {
	newCursor := m.chatList.Cursor + delta
	if newCursor < 0 || newCursor >= len(m.chatList.Items) {
		return nil
	}
	m.chatList.Cursor = newCursor

	// Update scroll
	visible := m.chatList.Height - 3
	if m.chatList.Cursor < m.chatList.Offset {
		m.chatList.Offset = m.chatList.Cursor
	} else if m.chatList.Cursor >= m.chatList.Offset+visible {
		m.chatList.Offset = m.chatList.Cursor - visible + 1
	}

	return m.openChat(newCursor)
}

// openChat selects a chat by its index in chatList.Items, clears stale state,
// and fetches messages. Every chat-open path should go through here.
func (m *Model) openChat(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.chatList.Items) {
		return nil
	}

	m.chatList.Cursor = idx
	m.chatList.Selected = idx

	chatIdx := m.chatList.Items[idx].Index
	chat := m.chats[chatIdx]
	name := chat.DisplayName
	if name == "" {
		name = m.contacts.Resolve(chat.ChatIdentifier)
	}

	// Save draft from current chat before switching
	if m.activeChatID != 0 {
		if v := m.input.Value(); v != "" {
			m.drafts[m.activeChatID] = v
		} else {
			delete(m.drafts, m.activeChatID)
		}
	}

	// Mark as read
	delete(m.unread, chat.ID)
	if idx < len(m.chatList.Items) {
		m.chatList.Items[idx].Unread = false
	}
	m.activeChatID = chat.ID

	// Reset view state completely
	m.messageView.ChatName = name
	m.messageView.Messages = nil
	m.messageView.Offset = 0
	m.focus = focusInput
	m.input.Reset()
	if draft, ok := m.drafts[chat.ID]; ok {
		m.input.TextInput.SetValue(draft)
	}
	m.input.Focus()

	fetchCmd := m.fetchMessages(chat.ID)
	if m.config.ExperimentalMarkRead {
		chatID := chat.ID
		markReadCmd := func() tea.Msg {
			return markReadResultMsg{err: m.db.MarkChatRead(chatID)}
		}
		return tea.Batch(fetchCmd, markReadCmd)
	}
	return fetchCmd
}

// waitForSentMessage polls the DB up to 5 times (500ms apart) until the
// message count increases, then does a final fetch to replace the optimistic message.
func (m *Model) waitForSentMessage(chatID int) tea.Cmd {
	prevCount := len(m.messages[chatID])
	limit := m.config.MessageLimit
	return func() tea.Msg {
		for i := 0; i < 5; i++ {
			time.Sleep(500 * time.Millisecond)
			msgs, err := m.db.FetchMessages(chatID, limit)
			if err == nil && len(msgs) > prevCount {
				return messagesFetchedMsg{chatID: chatID, msgs: msgs}
			}
		}
		// Final attempt regardless
		msgs, err := m.db.FetchMessages(chatID, limit)
		return messagesFetchedMsg{chatID: chatID, msgs: msgs, err: err}
	}
}

func (m *Model) fetchMessages(chatID int) tea.Cmd {
	limit := m.config.MessageLimit
	return func() tea.Msg {
		msgs, err := m.db.FetchMessages(chatID, limit)
		return messagesFetchedMsg{chatID: chatID, msgs: msgs, err: err}
	}
}

func (m *Model) sendMessage() tea.Cmd {
	text := m.input.Value()
	if text == "" || m.chatList.Selected < 0 {
		return nil
	}
	chatIdx := m.chatList.Items[m.chatList.Selected].Index
	recipient := m.chats[chatIdx].ChatIdentifier
	return func() tea.Msg {
		err := SendMessage(recipient, text)
		return sendResultMsg{err: err}
	}
}

func (m *Model) pollTick() tea.Cmd {
	return tea.Tick(m.config.PollInterval, func(t time.Time) tea.Msg {
		return pollTickMsg(t)
	})
}

func (m *Model) pollNewMessages() tea.Cmd {
	return func() tea.Msg {
		msgs, err := m.db.PollNewMessages()
		if err != nil {
			return newMessagesMsg{msgs: nil}
		}
		return newMessagesMsg{msgs: msgs}
	}
}

func (m *Model) setSidebarWidth(w int) {
	if w < 16 {
		w = 16
	}
	m.sidebarWidth = w
	m.chatList.SidebarWidth = w
	m.messageView.Width = m.width - w - 1
	m.input.SetWidth(m.width - w - 1)
}

func (m *Model) setStatus(msg string) {
	m.statusMsg = msg
	m.statusClear = time.Now().Add(5 * time.Second)
}

func (m *Model) chatsToItems() []ui.ChatItem {
	var items []ui.ChatItem
	seen := make(map[string]bool) // dedupe by resolved name

	for i, c := range m.chats {
		name := c.DisplayName
		if name == "" {
			name = m.contacts.Resolve(c.ChatIdentifier)
		}

		// Deduplicate: chats are sorted by recency, so first wins
		lowerName := strings.ToLower(name)
		if seen[lowerName] {
			continue
		}
		seen[lowerName] = true

		// Apply filter
		switch m.filter {
		case filterFavorites:
			if c.IsGroup || !m.isFavorite(name) {
				continue
			}
		case filterContacts:
			if c.IsGroup || !m.contacts.IsKnown(c.ChatIdentifier) {
				continue
			}
		}

		items = append(items, ui.ChatItem{
			ID:          c.ID,
			Index:       i,
			Name:        name,
			Time:        relativeTime(c.LastMessageAt),
			IsFromMe:    c.IsFromMe,
			ServiceName: c.ServiceName,
			Unread:      m.unread[c.ID],
		})
	}

	return items
}

func (m *Model) isFavorite(name string) bool {
	lower := strings.ToLower(name)
	for _, fav := range m.config.Favorites {
		if strings.ToLower(fav) == lower {
			return true
		}
	}
	return false
}

func (m *Model) messagesToItems(msgs []Message) []ui.MessageItem {
	items := make([]ui.MessageItem, len(msgs))
	for i, msg := range msgs {
		var reactions []ui.ReactionItem
		for _, r := range msg.Reactions {
			who := m.messageView.ChatName
			if r.IsFromMe {
				who = "You"
			}
			reactions = append(reactions, ui.ReactionItem{
				Verb: reactionVerb(r.Type),
				Who:  who,
			})
		}
		items[i] = ui.MessageItem{
			Text:       msg.Text,
			IsFromMe:   msg.IsFromMe,
			Timestamp:  msg.Timestamp,
			HasAttach:  msg.HasAttach,
			AttachType: msg.AttachType,
			Reactions:  reactions,
		}
	}
	return items
}

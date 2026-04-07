package ui

import "github.com/charmbracelet/lipgloss"

// Colors matched to Kintsugi Dark theme
var (
	// From theme palette
	Fg        = lipgloss.Color("#cacac2") // foreground
	FgBright  = lipgloss.Color("#dddddd") // bright foreground
	Dim       = lipgloss.Color("#75715e") // muted/comment
	Red       = lipgloss.Color("#b38f8f") // palette 1
	Blue      = lipgloss.Color("#6c7a8a") // palette 4
	Orange    = lipgloss.Color("#ebcb8b") // yellow/gold accent
	Purple    = lipgloss.Color("#b3a3d3") // palette 5
	Pink      = lipgloss.Color("#d3a3d3") // bright magenta
	Green     = lipgloss.Color("#a3be8c") // palette 2
	Selection = lipgloss.Color("#393b31") // selection background
	Gold      = lipgloss.Color("#dbad49") // kintsugi gold accent

	ChatListWidth = 22

	// Chat list
	ChatListPane = lipgloss.NewStyle().
			Width(ChatListWidth).
			BorderRight(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("#2a2a28"))

	ChatItemNormal = lipgloss.NewStyle().
			PaddingLeft(1).
			PaddingRight(1)

	ChatItemSelected = lipgloss.NewStyle().
				PaddingLeft(1).
				PaddingRight(1).
				Background(Selection).
				Foreground(FgBright).
				Bold(true)

	// Messages
	SentPrefix = lipgloss.NewStyle().
			Foreground(Gold).
			Bold(true)

	SentText = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#8fa3b3"))

	RecvPrefix = lipgloss.NewStyle().
			Foreground(FgBright).
			Bold(true)

	RecvText = lipgloss.NewStyle().
			Foreground(FgBright)

	ReactionText = lipgloss.NewStyle().
			Foreground(Dim).
			Italic(true)

	MessageTimestamp = lipgloss.NewStyle().
				Foreground(Dim)

	DateSeparator = lipgloss.NewStyle().
			Foreground(Gold)

	SendingIndicator = lipgloss.NewStyle().
				Foreground(Orange).
				Italic(true)

	// Input
	InputBar = lipgloss.NewStyle().
			BorderTop(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("#2a2a28")).
			PaddingLeft(1)

	// Status
	StatusLine = lipgloss.NewStyle().
			Foreground(Dim).
			PaddingLeft(1)

	ErrorStatus = lipgloss.NewStyle().
			Foreground(Red).
			PaddingLeft(1)

	// Header
	Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(FgBright).
		PaddingLeft(1).
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("#2a2a28"))

	HelpText = lipgloss.NewStyle().
			Foreground(Dim).
			Italic(true).
			Align(lipgloss.Center)

	UnreadDot = lipgloss.NewStyle().Foreground(Gold)

	PollDot    = lipgloss.NewStyle().Foreground(Dim).Render("·")
	PollDotOff = lipgloss.NewStyle().Foreground(Dim).Render(" ")
)

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func SendMessage(recipient, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("empty message")
	}

	// Determine service: email addresses use iMessage, phone numbers try iMessage
	service := "iMessage"

	// Escape for AppleScript
	escapeAS := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		return s
	}

	script := fmt.Sprintf(`
		tell application "Messages"
			set targetService to 1st account whose service type = %s
			set targetBuddy to participant "%s" of targetService
			send "%s" to targetBuddy
		end tell
	`, service, escapeAS(recipient), escapeAS(text))

	cmd := exec.Command("osascript", "-e", script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("send failed: %s (%w)", strings.TrimSpace(string(output)), err)
	}
	return nil
}

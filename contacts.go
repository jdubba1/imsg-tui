package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ContactStore struct {
	Contacts map[string]string `json:"contacts"` // identifier -> display name
	path     string
}

func NewContactStore() (*ContactStore, error) {
	configDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(configDir, ".config", "imsg-tui")
	path := filepath.Join(dir, "contacts.json")

	cs := &ContactStore{
		Contacts: make(map[string]string),
		path:     path,
	}

	// First, try to load from macOS Contacts database
	if sysContacts, err := loadSystemContacts(); err == nil {
		for k, v := range sysContacts {
			cs.Contacts[k] = v
		}
	}

	// Then overlay with user's contacts.json (takes priority)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("create config dir: %w", err)
			}
			// Save the system contacts we found
			if err := cs.Save(); err != nil {
				return nil, fmt.Errorf("write contacts: %w", err)
			}
			return cs, nil
		}
		return nil, fmt.Errorf("read contacts: %w", err)
	}

	// Parse user overrides
	var userContacts map[string]string
	if err := json.Unmarshal(data, &userContacts); err != nil {
		// Try nested format
		var nested struct {
			Contacts map[string]string `json:"contacts"`
		}
		if err2 := json.Unmarshal(data, &nested); err2 == nil {
			userContacts = nested.Contacts
		}
	}
	for k, v := range userContacts {
		cs.Contacts[k] = v
	}

	return cs, nil
}

func (cs *ContactStore) Resolve(identifier string) string {
	if name, ok := cs.Contacts[identifier]; ok {
		return name
	}
	// Try normalized phone lookup (strip formatting differences)
	normalized := normalizePhone(identifier)
	for k, v := range cs.Contacts {
		if normalizePhone(k) == normalized {
			return v
		}
	}
	return identifier
}

func (cs *ContactStore) IsKnown(identifier string) bool {
	if _, ok := cs.Contacts[identifier]; ok {
		return true
	}
	normalized := normalizePhone(identifier)
	for k := range cs.Contacts {
		if normalizePhone(k) == normalized {
			return true
		}
	}
	return false
}

func (cs *ContactStore) Save() error {
	data, err := json.MarshalIndent(cs.Contacts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cs.path, data, 0644)
}

// normalizePhone strips everything except digits from a phone number,
// and ensures US numbers are 10 digits (no country code prefix).
func normalizePhone(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	// Strip leading 1 for US numbers
	if len(s) == 11 && s[0] == '1' {
		s = s[1:]
	}
	return s
}

// loadSystemContacts reads the macOS Contacts (AddressBook) database
// and returns a map of phone/email -> "First Last".
func loadSystemContacts() (map[string]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	// Find the AddressBook database
	abDir := filepath.Join(home, "Library", "Application Support", "AddressBook")
	var dbPath string

	// Check Sources/*/AddressBook-v22.abcddb first (newer macOS)
	sourcesDir := filepath.Join(abDir, "Sources")
	entries, err := os.ReadDir(sourcesDir)
	if err == nil {
		for _, e := range entries {
			candidate := filepath.Join(sourcesDir, e.Name(), "AddressBook-v22.abcddb")
			if _, err := os.Stat(candidate); err == nil {
				dbPath = candidate
				break
			}
		}
	}

	// Fallback to direct path
	if dbPath == "" {
		candidate := filepath.Join(abDir, "AddressBook-v22.abcddb")
		if _, err := os.Stat(candidate); err == nil {
			dbPath = candidate
		}
	}

	if dbPath == "" {
		return nil, fmt.Errorf("AddressBook database not found")
	}

	db, err := sql.Open("sqlite3", dbPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open AddressBook: %w", err)
	}
	defer db.Close()

	contacts := make(map[string]string)

	// Load phone numbers
	phoneRows, err := db.Query(`
		SELECT p.ZFULLNUMBER, r.ZFIRSTNAME, r.ZLASTNAME
		FROM ZABCDPHONENUMBER p
		JOIN ZABCDRECORD r ON r.Z_PK = p.ZOWNER
		WHERE p.ZFULLNUMBER IS NOT NULL
	`)
	if err == nil {
		defer phoneRows.Close()
		for phoneRows.Next() {
			var phone string
			var first, last sql.NullString
			if err := phoneRows.Scan(&phone, &first, &last); err != nil {
				continue
			}
			name := buildName(first, last)
			if name != "" && phone != "" {
				// Store with + prefix as iMessage uses E.164
				normalized := "+" + normalizeToE164(phone)
				contacts[normalized] = name
			}
		}
	}

	// Load email addresses
	emailRows, err := db.Query(`
		SELECT e.ZADDRESS, r.ZFIRSTNAME, r.ZLASTNAME
		FROM ZABCDEMAILADDRESS e
		JOIN ZABCDRECORD r ON r.Z_PK = e.ZOWNER
		WHERE e.ZADDRESS IS NOT NULL
	`)
	if err == nil {
		defer emailRows.Close()
		for emailRows.Next() {
			var email string
			var first, last sql.NullString
			if err := emailRows.Scan(&email, &first, &last); err != nil {
				continue
			}
			name := buildName(first, last)
			if name != "" && email != "" {
				contacts[strings.ToLower(email)] = name
			}
		}
	}

	return contacts, nil
}

func buildName(first, last sql.NullString) string {
	parts := []string{}
	if first.Valid && first.String != "" {
		parts = append(parts, first.String)
	}
	if last.Valid && last.String != "" {
		parts = append(parts, last.String)
	}
	return strings.Join(parts, " ")
}

// normalizeToE164 converts a phone number to digits with country code.
func normalizeToE164(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	// Assume US if 10 digits
	if len(s) == 10 {
		s = "1" + s
	}
	return s
}

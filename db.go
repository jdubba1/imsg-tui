package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	_ "github.com/mattn/go-sqlite3"
)

const appleEpochOffset = 978307200 // seconds between Unix epoch and 2001-01-01

type Chat struct {
	ID             int
	ChatIdentifier string
	DisplayName    string
	LastMessage    string
	LastMessageAt  time.Time
	IsFromMe       bool
	ServiceName    string
	IsGroup        bool
}

type Message struct {
	ID           int
	GUID         string
	Text         string
	IsFromMe     bool
	Timestamp    time.Time
	HasAttach    bool
	AttachType   string
	Reactions    []Reaction
}

type Reaction struct {
	Type     int  // 2000=Loved, 2001=Liked, 2002=Disliked, 2003=Laughed, 2004=Emphasized, 2005=Questioned
	IsFromMe bool
}

func reactionVerb(rtype int) string {
	switch rtype {
	case 2000:
		return "loved"
	case 2001:
		return "liked"
	case 2002:
		return "disliked"
	case 2003:
		return "laughed at"
	case 2004:
		return "emphasized"
	case 2005:
		return "questioned"
	default:
		return "reacted to"
	}
}

type DB struct {
	conn      *sql.DB
	writeConn *sql.DB
	mu        sync.Mutex
	lastSeen  int
}

func OpenDB() (*DB, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(home, "Library", "Messages", "chat.db")

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("chat.db not found at %s\n\nGrant Full Disk Access to your terminal:\n  System Settings → Privacy & Security → Full Disk Access\nThen restart your terminal", dbPath)
	}

	conn, err := sql.Open("sqlite3", dbPath+"?mode=ro&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("open chat.db: %w", err)
	}

	// Test access
	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM chat").Scan(&count); err != nil {
		conn.Close()
		return nil, fmt.Errorf("cannot read chat.db — grant Full Disk Access to your terminal:\n  System Settings → Privacy & Security → Full Disk Access\n\n(%w)", err)
	}

	return &DB{conn: conn}, nil
}

func (db *DB) Close() error {
	if db.writeConn != nil {
		db.writeConn.Close()
	}
	return db.conn.Close()
}

func (db *DB) OpenDBWrite() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dbPath := filepath.Join(home, "Library", "Messages", "chat.db")
	conn, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL")
	if err != nil {
		return fmt.Errorf("open chat.db for writing: %w", err)
	}
	db.writeConn = conn
	return nil
}

func (db *DB) MarkChatRead(chatID int) error {
	if db.writeConn == nil {
		return nil
	}
	now := timeToAppleTime(time.Now())
	_, err := db.writeConn.Exec(`
		UPDATE message SET is_read = 1, date_read = ?
		WHERE ROWID IN (
			SELECT m.ROWID FROM message m
			JOIN chat_message_join cmj ON cmj.message_id = m.ROWID
			WHERE cmj.chat_id = ? AND m.is_from_me = 0 AND m.is_read = 0
		)
	`, now, chatID)
	return err
}

func timeToAppleTime(t time.Time) int64 {
	return (t.Unix() - appleEpochOffset) * 1_000_000_000
}

func (db *DB) FetchChats() ([]Chat, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	query := `
		SELECT
			c.ROWID,
			c.chat_identifier,
			c.display_name,
			c.service_name,
			c.room_name,
			m.ROWID,
			m.text,
			m.attributedBody,
			m.is_from_me,
			m.date
		FROM chat c
		JOIN chat_message_join cmj ON cmj.chat_id = c.ROWID
		JOIN message m ON m.ROWID = cmj.message_id
		WHERE m.ROWID = (
			SELECT cmj2.message_id
			FROM chat_message_join cmj2
			JOIN message m2 ON m2.ROWID = cmj2.message_id
			WHERE cmj2.chat_id = c.ROWID
			ORDER BY m2.date DESC
			LIMIT 1
		)
		ORDER BY m.date DESC
	`

	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, fmt.Errorf("fetch chats: %w", err)
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		var c Chat
		var msgID int
		var text sql.NullString
		var attrBody []byte
		var isFromMe int
		var appleDate int64
		var roomName sql.NullString

		if err := rows.Scan(&c.ID, &c.ChatIdentifier, &c.DisplayName, &c.ServiceName,
			&roomName, &msgID, &text, &attrBody, &isFromMe, &appleDate); err != nil {
			continue
		}

		c.IsGroup = roomName.Valid && roomName.String != ""
		c.IsFromMe = isFromMe == 1
		c.LastMessageAt = appleTimeToTime(appleDate)

		if text.Valid && text.String != "" {
			c.LastMessage = text.String
		} else if len(attrBody) > 0 {
			c.LastMessage = parseAttributedBody(attrBody)
		}

		if db.lastSeen < msgID {
			db.lastSeen = msgID
		}

		chats = append(chats, c)
	}
	return chats, rows.Err()
}

func (db *DB) FetchMessages(chatID, limit int) ([]Message, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	query := `
		SELECT m.ROWID, m.guid, m.text, m.attributedBody, m.is_from_me, m.date,
			   m.cache_has_attachments,
			   m.associated_message_type,
			   m.associated_message_guid,
			   COALESCE(
				   (SELECT a.mime_type FROM attachment a
					JOIN message_attachment_join maj ON maj.attachment_id = a.ROWID
					WHERE maj.message_id = m.ROWID LIMIT 1),
				   ''
			   ) as attach_type
		FROM message m
		JOIN chat_message_join cmj ON cmj.message_id = m.ROWID
		WHERE cmj.chat_id = ?
		ORDER BY m.date DESC
		LIMIT ?
	`

	rows, err := db.conn.Query(query, chatID, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch messages: %w", err)
	}
	defer rows.Close()

	var allMsgs []Message
	var reactions []struct {
		rtype    int
		isFromMe bool
		targetGUID string
	}

	for rows.Next() {
		var msg Message
		var text sql.NullString
		var attrBody []byte
		var isFromMe, hasAttach, assocType int
		var appleDate int64
		var attachType string
		var assocGUID sql.NullString

		if err := rows.Scan(&msg.ID, &msg.GUID, &text, &attrBody, &isFromMe, &appleDate,
			&hasAttach, &assocType, &assocGUID, &attachType); err != nil {
			continue
		}

		msg.IsFromMe = isFromMe == 1
		msg.Timestamp = appleTimeToTime(appleDate)
		msg.HasAttach = hasAttach == 1

		if msg.HasAttach {
			msg.AttachType = friendlyAttachType(attachType)
		}

		// Reaction — collect separately, don't add as message
		if assocType >= 2000 && assocType <= 2005 {
			if assocGUID.Valid {
				// Strip "p:0/" or "bp:" prefix from guid
				guid := assocGUID.String
				for _, prefix := range []string{"p:0/", "p:1/", "bp:"} {
					if strings.HasPrefix(guid, prefix) {
						guid = guid[len(prefix):]
						break
					}
				}
				reactions = append(reactions, struct {
					rtype      int
					isFromMe   bool
					targetGUID string
				}{assocType, msg.IsFromMe, guid})
			}
			if db.lastSeen < msg.ID {
				db.lastSeen = msg.ID
			}
			continue
		}

		if text.Valid && text.String != "" {
			msg.Text = text.String
		} else if len(attrBody) > 0 {
			msg.Text = parseAttributedBody(attrBody)
		} else if msg.HasAttach {
			msg.Text = ""
		}

		if db.lastSeen < msg.ID {
			db.lastSeen = msg.ID
		}

		allMsgs = append(allMsgs, msg)
	}

	// Reverse to chronological order (query was DESC)
	for i, j := 0, len(allMsgs)-1; i < j; i, j = i+1, j-1 {
		allMsgs[i], allMsgs[j] = allMsgs[j], allMsgs[i]
	}

	// Attach reactions to their parent messages
	guidIndex := make(map[string]int)
	for i, m := range allMsgs {
		guidIndex[m.GUID] = i
	}
	for _, r := range reactions {
		if idx, ok := guidIndex[r.targetGUID]; ok {
			allMsgs[idx].Reactions = append(allMsgs[idx].Reactions, Reaction{
				Type:     r.rtype,
				IsFromMe: r.isFromMe,
			})
		}
	}

	return allMsgs, rows.Err()
}

func (db *DB) PollNewMessages() (map[int][]Message, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	query := `
		SELECT m.ROWID, m.text, m.attributedBody, m.is_from_me, m.date,
			   m.cache_has_attachments,
			   m.associated_message_type,
			   cmj.chat_id,
			   COALESCE(
				   (SELECT a.mime_type FROM attachment a
					JOIN message_attachment_join maj ON maj.attachment_id = a.ROWID
					WHERE maj.message_id = m.ROWID LIMIT 1),
				   ''
			   ) as attach_type
		FROM message m
		JOIN chat_message_join cmj ON cmj.message_id = m.ROWID
		JOIN chat c ON c.ROWID = cmj.chat_id
		WHERE m.ROWID > ?
		AND (c.room_name IS NULL OR c.room_name = '')
		ORDER BY m.date ASC
	`

	rows, err := db.conn.Query(query, db.lastSeen)
	if err != nil {
		return nil, fmt.Errorf("poll messages: %w", err)
	}
	defer rows.Close()

	result := make(map[int][]Message)
	for rows.Next() {
		var msg Message
		var text sql.NullString
		var attrBody []byte
		var isFromMe, hasAttach, chatID, assocType int
		var appleDate int64
		var attachType string

		if err := rows.Scan(&msg.ID, &text, &attrBody, &isFromMe, &appleDate,
			&hasAttach, &assocType, &chatID, &attachType); err != nil {
			continue
		}

		// Skip reactions — they'll be picked up on next full fetch
		if assocType >= 2000 && assocType <= 2005 {
			if db.lastSeen < msg.ID {
				db.lastSeen = msg.ID
			}
			continue
		}

		msg.IsFromMe = isFromMe == 1
		msg.Timestamp = appleTimeToTime(appleDate)
		msg.HasAttach = hasAttach == 1

		if msg.HasAttach {
			msg.AttachType = friendlyAttachType(attachType)
		}

		if text.Valid && text.String != "" {
			msg.Text = text.String
		} else if len(attrBody) > 0 {
			msg.Text = parseAttributedBody(attrBody)
		} else if msg.HasAttach {
			msg.Text = ""
		}

		if db.lastSeen < msg.ID {
			db.lastSeen = msg.ID
		}

		result[chatID] = append(result[chatID], msg)
	}

	return result, rows.Err()
}

func appleTimeToTime(appleDate int64) time.Time {
	if appleDate == 0 {
		return time.Time{}
	}
	// Apple stores as nanoseconds since 2001-01-01
	seconds := appleDate / 1_000_000_000
	nanos := appleDate % 1_000_000_000
	return time.Unix(seconds+appleEpochOffset, nanos)
}

// parseAttributedBody extracts the plain text from an NSAttributedString
// typedstream blob stored in chat.db's attributedBody column.
//
// The typedstream format after "NSString" is:
//
//	\x01\x94\x84\x01\x2B <length> <utf8-text>
//
// where \x2B ('+') is a type marker (not content), and length is either
// a single byte (<0x80) or 0x81 followed by a 2-byte LE uint16.
func parseAttributedBody(blob []byte) string {
	marker := []byte("NSString")
	idx := bytes.Index(blob, marker)
	if idx < 0 {
		return ""
	}

	rest := blob[idx+len(marker):]

	// Look for the '+' type marker (0x2B) which precedes the length+text
	for i := 0; i < len(rest) && i < 20; i++ {
		if rest[i] != 0x2B {
			continue
		}
		data := rest[i+1:]
		if len(data) == 0 {
			break
		}

		var length int
		var start int

		if data[0] == 0x81 && len(data) >= 3 {
			// Two-byte LE length
			length = int(data[1]) | int(data[2])<<8
			start = 3
		} else if data[0] < 0x80 {
			// Single byte length
			length = int(data[0])
			start = 1
		} else {
			continue
		}

		if length == 0 || start+length > len(data) {
			continue
		}

		text := data[start : start+length]
		if s := cleanUTF8(text); s != "" {
			return s
		}
	}

	return ""
}

// cleanUTF8 returns a sanitized string with only valid printable runes.
func cleanUTF8(data []byte) string {
	var b strings.Builder
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size <= 1 {
			i++
			continue
		}
		if unicode.IsPrint(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		}
		i += size
	}
	return strings.TrimSpace(b.String())
}

func friendlyAttachType(mimeType string) string {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return "image"
	case strings.HasPrefix(mimeType, "video/"):
		return "video"
	case strings.HasPrefix(mimeType, "audio/"):
		return "audio"
	case mimeType == "":
		return "attachment"
	default:
		return "attachment"
	}
}

func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	diff := now.Sub(t)

	switch {
	case diff < time.Minute:
		return "now"
	case diff < time.Hour:
		m := int(diff.Minutes())
		return fmt.Sprintf("%dm", m)
	case diff < 24*time.Hour:
		h := int(diff.Hours())
		return fmt.Sprintf("%dh", h)
	case diff < 7*24*time.Hour:
		d := int(diff.Hours() / 24)
		return fmt.Sprintf("%dd", d)
	default:
		if t.Year() == now.Year() {
			return t.Format("Jan 2")
		}
		return t.Format("1/2/06")
	}
}

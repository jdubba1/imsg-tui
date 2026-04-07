package main

import (
	"database/sql"
	"fmt"
	"math/rand"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// demoPhone returns a deterministic phone for the i-th demo contact, so the
// chat identifiers stay in sync with the seeded contact store.
func demoPhone(i int) string {
	return fmt.Sprintf("+1555010%04d", i+1)
}

// InsertDemoOutgoing appends a fake outgoing message to the in-memory demo DB
// so the UI can render sent messages without hitting the real Messages app.
func (d *DB) InsertDemoOutgoing(chatID int, text string) error {
	var maxID sql.NullInt64
	if err := d.conn.QueryRow(`SELECT MAX(ROWID) FROM message`).Scan(&maxID); err != nil {
		return fmt.Errorf("max rowid: %w", err)
	}
	msgID := maxID.Int64 + 1
	appleDate := (time.Now().Unix() - appleEpochOffset) * 1_000_000_000
	guid := fmt.Sprintf("demo-out-%d", msgID)

	if _, err := d.conn.Exec(
		`INSERT INTO message (ROWID, guid, text, is_from_me, date, cache_has_attachments, associated_message_type, is_read)
		 VALUES (?, ?, ?, 1, ?, 0, 0, 1)`,
		msgID, guid, text, appleDate,
	); err != nil {
		return fmt.Errorf("insert demo message: %w", err)
	}
	if _, err := d.conn.Exec(
		`INSERT INTO chat_message_join (chat_id, message_id) VALUES (?, ?)`,
		chatID, msgID,
	); err != nil {
		return fmt.Errorf("insert demo join: %w", err)
	}
	return nil
}

// DemoContacts returns the (identifier -> display name) map used to seed
// the demo ContactStore so the Contacts tab is populated.
func DemoContacts() map[string]string {
	out := make(map[string]string, len(demoNames))
	for i, name := range demoNames {
		out[demoPhone(i)] = name
	}
	return out
}

var demoNames = []string{
	"Alex", "Jordan", "Sam", "Taylor", "Morgan",
	"Casey", "Riley", "Quinn", "Avery", "Blake",
}

var demoMessages = [][]string{
	// Alex
	{
		"hey are you free this weekend?",
		"was thinking we could grab coffee",
		"that new place on 5th opened up",
		"Yeah I'm down! Saturday morning?",
		"perfect, 10am works for me",
		"see you there",
	},
	// Jordan
	{
		"did you see the game last night?",
		"absolute chaos in the 4th quarter",
		"Haha yeah I couldn't believe that last play",
		"we should go to a game sometime",
		"I'll look at tickets",
	},
	// Sam
	{
		"running about 10 min late",
		"no worries take your time",
		"ok here now, by the entrance",
		"see you!",
		"that was so fun, thanks for organizing",
		"we need to do that more often",
		"agreed, maybe next month?",
	},
	// Taylor
	{
		"Happy birthday!!",
		"Thank you!! Means a lot",
		"doing anything fun to celebrate?",
		"just dinner with a few people tonight",
		"nice, have the best time",
	},
	// Morgan
	{
		"can you send me that link from earlier?",
		"which one? the article or the video",
		"the article about the new park",
		"got it, just sent it to your email",
		"perfect thanks!",
	},
	// Casey
	{
		"flight just landed",
		"Nice! How was the trip?",
		"amazing, the food alone was worth it",
		"you have to try the place I sent you",
		"adding it to my list right now",
		"also brought you back something",
		"you didn't have to do that!",
		"I wanted to, you'll love it",
	},
	// Riley
	{
		"are we still on for Tuesday?",
		"yes! 7pm right?",
		"yep, I'll reserve a table",
		"sounds good, see you then",
	},
	// Quinn
	{
		"just finished that book you recommended",
		"and?? what did you think",
		"honestly one of the best I've read this year",
		"RIGHT I told you",
		"do you have any more recs?",
		"oh I have a whole list, sending now",
	},
	// Avery
	{
		"check your email when you get a chance",
		"just saw it, looks great!",
		"cool, let me know if anything needs changes",
		"will do, probably by end of day",
		"no rush at all",
	},
	// Blake
	{
		"yo",
		"what's up",
		"nothing much, bored",
		"want to go for a walk?",
		"sure, meet at the park in 20?",
		"bet",
	},
}

// OpenDemoDB creates an in-memory sqlite database seeded with fake chat data.
func OpenDemoDB() (*DB, error) {
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("open demo db: %w", err)
	}

	if err := seedDemoDB(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("seed demo db: %w", err)
	}

	return &DB{conn: conn}, nil
}

func seedDemoDB(conn *sql.DB) error {
	schema := `
		CREATE TABLE chat (
			ROWID INTEGER PRIMARY KEY,
			chat_identifier TEXT,
			display_name TEXT,
			service_name TEXT,
			room_name TEXT
		);
		CREATE TABLE message (
			ROWID INTEGER PRIMARY KEY,
			guid TEXT,
			text TEXT,
			attributedBody BLOB,
			is_from_me INTEGER,
			date INTEGER,
			cache_has_attachments INTEGER DEFAULT 0,
			associated_message_type INTEGER DEFAULT 0,
			associated_message_guid TEXT,
			is_read INTEGER DEFAULT 1,
			date_read INTEGER DEFAULT 0
		);
		CREATE TABLE chat_message_join (
			chat_id INTEGER,
			message_id INTEGER
		);
		CREATE TABLE attachment (
			ROWID INTEGER PRIMARY KEY,
			mime_type TEXT
		);
		CREATE TABLE message_attachment_join (
			message_id INTEGER,
			attachment_id INTEGER
		);
	`
	if _, err := conn.Exec(schema); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}

	now := time.Now()
	msgID := 1

	for i, name := range demoNames {
		chatID := i + 1
		phone := demoPhone(i)

		if _, err := conn.Exec(
			`INSERT INTO chat (ROWID, chat_identifier, display_name, service_name, room_name)
			 VALUES (?, ?, ?, 'iMessage', '')`,
			chatID, phone, name,
		); err != nil {
			return fmt.Errorf("insert chat %s: %w", name, err)
		}

		msgs := demoMessages[i]
		// Start messages spread over the last few days
		baseTime := now.Add(-time.Duration(len(msgs)) * 47 * time.Minute)
		// Stagger per-contact so they don't all have the same timestamps
		baseTime = baseTime.Add(-time.Duration(i) * 3 * time.Hour)

		for j, text := range msgs {
			isFromMe := 0
			if j%3 == 1 || j%5 == 3 { // mix of sent/received
				isFromMe = 1
			}

			ts := baseTime.Add(time.Duration(j) * (30 + time.Duration(rand.Intn(40))) * time.Minute)
			appleDate := (ts.Unix() - appleEpochOffset) * 1_000_000_000

			guid := fmt.Sprintf("demo-%d-%d", chatID, j)

			if _, err := conn.Exec(
				`INSERT INTO message (ROWID, guid, text, is_from_me, date, cache_has_attachments, associated_message_type, is_read)
				 VALUES (?, ?, ?, ?, ?, 0, 0, 1)`,
				msgID, guid, text, isFromMe, appleDate,
			); err != nil {
				return fmt.Errorf("insert message: %w", err)
			}

			if _, err := conn.Exec(
				`INSERT INTO chat_message_join (chat_id, message_id) VALUES (?, ?)`,
				chatID, msgID,
			); err != nil {
				return fmt.Errorf("insert chat_message_join: %w", err)
			}

			msgID++
		}
	}

	return nil
}

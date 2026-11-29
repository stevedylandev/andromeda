// Package store holds the SQLite persistence layer shared by the jeeves
// web server and the terminal UI.
package store

import (
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/stevedylandev/andromeda/pkg/auth"
)

const Schema = `
CREATE TABLE IF NOT EXISTS conversations (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    short_id   TEXT NOT NULL UNIQUE,
    title      TEXT NOT NULL,
    model      TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_conversations_updated ON conversations(updated_at DESC);

CREATE TABLE IF NOT EXISTS messages (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role            TEXT NOT NULL CHECK(role IN ('user', 'assistant')),
    content         TEXT NOT NULL DEFAULT '',
    reasoning       TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_messages_conversation ON messages(conversation_id, id);

CREATE TABLE IF NOT EXISTS attachments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    filename   TEXT NOT NULL,
    mime_type  TEXT NOT NULL,
    size       INTEGER NOT NULL,
    data       BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_message ON attachments(message_id);
`

type Conversation struct {
	ID        int64  `json:"id"`
	ShortID   string `json:"short_id"`
	Title     string `json:"title"`
	Model     string `json:"model"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type Message struct {
	ID             int64        `json:"id"`
	ConversationID int64        `json:"conversation_id"`
	Role           string       `json:"role"`
	Content        string       `json:"content"`
	Reasoning      string       `json:"reasoning"`
	CreatedAt      string       `json:"created_at"`
	Attachments    []Attachment `json:"attachments"`
}

type Attachment struct {
	ID        int64  `json:"id"`
	MessageID int64  `json:"message_id"`
	Filename  string `json:"filename"`
	MIMEType  string `json:"mime_type"`
	Size      int64  `json:"size"`
	Data      []byte `json:"-"`
}

func scanConversation(row interface{ Scan(...any) error }) (*Conversation, error) {
	var conversation Conversation
	err := row.Scan(
		&conversation.ID,
		&conversation.ShortID,
		&conversation.Title,
		&conversation.Model,
		&conversation.CreatedAt,
		&conversation.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &conversation, nil
}

func ListConversations(db *sql.DB) ([]Conversation, error) {
	// Only list conversations that already have messages: freshly created
	// ones stay hidden until their first message, since the UIs already
	// offer a dedicated "new conversation" button.
	rows, err := db.Query(`SELECT c.id, c.short_id, c.title, c.model, c.created_at, c.updated_at
		FROM conversations c
		WHERE EXISTS (SELECT 1 FROM messages WHERE messages.conversation_id = c.id)
		ORDER BY c.updated_at DESC, c.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	conversations := make([]Conversation, 0)
	for rows.Next() {
		conversation, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		conversations = append(conversations, *conversation)
	}
	return conversations, rows.Err()
}

func GetConversation(db *sql.DB, shortID string) (*Conversation, error) {
	return scanConversation(db.QueryRow(`SELECT id, short_id, title, model, created_at, updated_at
		FROM conversations WHERE short_id = ?`, shortID))
}

func CreateConversation(db *sql.DB, model string) (*Conversation, error) {
	shortID, err := auth.GenerateShortID(10)
	if err != nil {
		return nil, err
	}
	result, err := db.Exec(`INSERT INTO conversations (short_id, title, model) VALUES (?, 'New conversation', ?)`, shortID, model)
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	return scanConversation(db.QueryRow(`SELECT id, short_id, title, model, created_at, updated_at
		FROM conversations WHERE id = ?`, id))
}

func UpdateConversationModel(db *sql.DB, id int64, model string) error {
	_, err := db.Exec(`UPDATE conversations SET model = ? WHERE id = ?`, model, id)
	return err
}

// RenameConversation sets the title of the conversation with the given short
// ID. The title is normalized the same way auto-generated titles are. It
// returns (nil, nil) when no conversation matches and an error when the
// normalized title would be empty.
func RenameConversation(db *sql.DB, shortID, title string) (*Conversation, error) {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || !utf8.ValidString(title) {
		return nil, errors.New("enter a title")
	}
	runes := []rune(title)
	if len(runes) > 60 {
		title = string(runes[:57]) + "..."
	}
	result, err := db.Exec(`UPDATE conversations SET title = ? WHERE short_id = ?`, title, shortID)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, nil
	}
	return scanConversation(db.QueryRow(`SELECT id, short_id, title, model, created_at, updated_at
		FROM conversations WHERE short_id = ?`, shortID))
}

func DeleteConversation(db *sql.DB, shortID string) (bool, error) {
	result, err := db.Exec(`DELETE FROM conversations WHERE short_id = ?`, shortID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func scanMessage(row interface{ Scan(...any) error }) (*Message, error) {
	var message Message
	err := row.Scan(
		&message.ID,
		&message.ConversationID,
		&message.Role,
		&message.Content,
		&message.Reasoning,
		&message.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &message, nil
}

func ListMessages(db *sql.DB, conversationID int64, includeData bool) ([]Message, error) {
	rows, err := db.Query(`SELECT id, conversation_id, role, content, reasoning, created_at
		FROM messages WHERE conversation_id = ? ORDER BY id`, conversationID)
	if err != nil {
		return nil, err
	}

	messages := make([]Message, 0)
	for rows.Next() {
		message, err := scanMessage(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		messages = append(messages, *message)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range messages {
		attachments, err := listAttachments(db, messages[i].ID, includeData)
		if err != nil {
			return nil, err
		}
		messages[i].Attachments = attachments
	}
	return messages, nil
}

func GetMessage(db *sql.DB, id int64) (*Message, error) {
	message, err := scanMessage(db.QueryRow(`SELECT id, conversation_id, role, content, reasoning, created_at
		FROM messages WHERE id = ?`, id))
	if err != nil || message == nil {
		return message, err
	}
	message.Attachments, err = listAttachments(db, id, false)
	return message, err
}

func listAttachments(db *sql.DB, messageID int64, includeData bool) ([]Attachment, error) {
	columns := "id, message_id, filename, mime_type, size"
	if includeData {
		columns += ", data"
	}
	rows, err := db.Query(`SELECT `+columns+` FROM attachments WHERE message_id = ? ORDER BY id`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	attachments := make([]Attachment, 0)
	for rows.Next() {
		var attachment Attachment
		if includeData {
			err = rows.Scan(&attachment.ID, &attachment.MessageID, &attachment.Filename, &attachment.MIMEType, &attachment.Size, &attachment.Data)
		} else {
			err = rows.Scan(&attachment.ID, &attachment.MessageID, &attachment.Filename, &attachment.MIMEType, &attachment.Size)
		}
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, attachment)
	}
	return attachments, rows.Err()
}

func CreateMessage(db *sql.DB, conversationID int64, role, content, reasoning string, attachments []Attachment) (*Message, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var previousMessages int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM messages WHERE conversation_id = ?`, conversationID).Scan(&previousMessages); err != nil {
		return nil, err
	}
	result, err := tx.Exec(`INSERT INTO messages (conversation_id, role, content, reasoning) VALUES (?, ?, ?, ?)`, conversationID, role, content, reasoning)
	if err != nil {
		return nil, err
	}
	messageID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	for i := range attachments {
		attachments[i].MessageID = messageID
		result, err = tx.Exec(`INSERT INTO attachments (message_id, filename, mime_type, size, data) VALUES (?, ?, ?, ?, ?)`,
			messageID, attachments[i].Filename, attachments[i].MIMEType, attachments[i].Size, attachments[i].Data)
		if err != nil {
			return nil, err
		}
		attachments[i].ID, err = result.LastInsertId()
		if err != nil {
			return nil, err
		}
	}

	if previousMessages == 0 && role == "user" {
		title := ConversationTitle(content, attachments)
		if _, err := tx.Exec(`UPDATE conversations SET title = ? WHERE id = ?`, title, conversationID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE conversations SET updated_at = datetime('now') WHERE id = ?`, conversationID); err != nil {
		return nil, err
	}

	var createdAt string
	if err := tx.QueryRow(`SELECT created_at FROM messages WHERE id = ?`, messageID).Scan(&createdAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Message{
		ID:             messageID,
		ConversationID: conversationID,
		Role:           role,
		Content:        content,
		Reasoning:      reasoning,
		CreatedAt:      createdAt,
		Attachments:    attachments,
	}, nil
}

func ConversationTitle(content string, attachments []Attachment) string {
	title := strings.Join(strings.Fields(content), " ")
	if title == "" && len(attachments) > 0 {
		title = attachments[0].Filename
	}
	if title == "" {
		return "New conversation"
	}
	runes := []rune(title)
	if len(runes) > 60 {
		title = string(runes[:57]) + "..."
	}
	if !utf8.ValidString(title) {
		return "New conversation"
	}
	return title
}

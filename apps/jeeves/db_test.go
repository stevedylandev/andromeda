package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
	sharedsqlite "github.com/stevedylandev/andromeda/pkg/sqlite"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sharedsqlite.Open(filepath.Join(t.TempDir(), "jeeves-test.sqlite"), schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestConversationAndMessagePersistence(t *testing.T) {
	db := testDB(t)
	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}
	if len(conversation.ShortID) != 10 {
		t.Fatalf("short ID = %q", conversation.ShortID)
	}
	attachments := []Attachment{{Filename: "note.txt", MIMEType: "text/plain; charset=utf-8", Data: []byte("hello"), Size: 5}}
	user, err := createMessage(db, conversation.ID, "user", "A title", "", attachments)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createMessage(db, conversation.ID, "assistant", "Answer", "Private reasoning", nil); err != nil {
		t.Fatal(err)
	}

	loaded, err := getConversation(db, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "A title" {
		t.Fatalf("title = %q", loaded.Title)
	}
	messages, err := listMessages(db, conversation.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || len(messages[0].Attachments) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	if string(messages[0].Attachments[0].Data) != "hello" || messages[0].Attachments[0].MessageID != user.ID {
		t.Fatalf("attachment = %#v", messages[0].Attachments[0])
	}
	metadata, err := listMessages(db, conversation.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if metadata[0].Attachments[0].Data != nil {
		t.Fatal("attachment data loaded when metadata only was requested")
	}

	deleted, err := deleteConversation(db, conversation.ShortID)
	if err != nil || !deleted {
		t.Fatalf("deleted = %v, err = %v", deleted, err)
	}
	messages, err = listMessages(db, conversation.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatal("messages were not deleted with conversation")
	}
}

func TestConversationTitle(t *testing.T) {
	if got := conversationTitle("  hello\n there  ", nil); got != "hello there" {
		t.Fatalf("title = %q", got)
	}
	if got := conversationTitle("", []Attachment{{Filename: "document.pdf"}}); got != "document.pdf" {
		t.Fatalf("attachment title = %q", got)
	}
	long := strings.Repeat("a", 80)
	if got := []rune(conversationTitle(long, nil)); len(got) != 60 || !strings.HasSuffix(string(got), "...") {
		t.Fatalf("truncated title = %q", string(got))
	}
}

func TestListConversationsHidesEmptyConversations(t *testing.T) {
	db := testDB(t)
	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}

	// A freshly created conversation stays out of the list.
	conversations, err := listConversations(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 0 {
		t.Fatalf("empty conversation listed: %#v", conversations)
	}

	// The first user message makes it visible.
	if _, err := createMessage(db, conversation.ID, "user", "Hello", "", nil); err != nil {
		t.Fatal(err)
	}
	conversations, err = listConversations(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 || conversations[0].ShortID != conversation.ShortID {
		t.Fatalf("list = %#v", conversations)
	}
}

func TestRenameConversation(t *testing.T) {
	db := testDB(t)
	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}

	renamed, err := renameConversation(db, conversation.ShortID, "  Quarterly\n plans  ")
	if err != nil {
		t.Fatal(err)
	}
	if renamed == nil || renamed.Title != "Quarterly plans" {
		t.Fatalf("renamed = %#v", renamed)
	}

	loaded, err := getConversation(db, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Quarterly plans" {
		t.Fatalf("persisted title = %q", loaded.Title)
	}

	renamed, err = renameConversation(db, conversation.ShortID, strings.Repeat("a", 80))
	if err != nil {
		t.Fatal(err)
	}
	if got := []rune(renamed.Title); len(got) != 60 || !strings.HasSuffix(renamed.Title, "...") {
		t.Fatalf("truncated rename = %q", renamed.Title)
	}

	missing, err := renameConversation(db, "missing000", "Title")
	if err != nil {
		t.Fatal(err)
	}
	if missing != nil {
		t.Fatalf("missing rename = %#v", missing)
	}

	if _, err := renameConversation(db, conversation.ShortID, "   "); err == nil {
		t.Fatal("blank title accepted")
	}
}

func TestSetConversationPublic(t *testing.T) {
	db := testDB(t)
	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}
	if conversation.Public {
		t.Fatal("new conversations should default to private")
	}

	updated, err := setConversationPublic(db, conversation.ShortID, true)
	if err != nil || updated == nil || !updated.Public {
		t.Fatalf("public = %#v, %v", updated, err)
	}
	loaded, err := getConversation(db, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Public {
		t.Fatal("public flag not persisted")
	}

	// Re-applying the same value still finds the conversation.
	updated, err = setConversationPublic(db, conversation.ShortID, true)
	if err != nil || updated == nil || !updated.Public {
		t.Fatalf("re-public = %#v, %v", updated, err)
	}

	private, err := setConversationPublic(db, conversation.ShortID, false)
	if err != nil || private == nil || private.Public {
		t.Fatalf("private = %#v, %v", private, err)
	}
	loaded, err = getConversation(db, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Public {
		t.Fatal("private flag not persisted")
	}

	missing, err := setConversationPublic(db, "missing000", true)
	if err != nil || missing != nil {
		t.Fatalf("missing share = %#v, %v", missing, err)
	}
}

func TestMigrateAddsPublicColumn(t *testing.T) {
	// A database created before conversations could be shared.
	const legacySchema = `
CREATE TABLE IF NOT EXISTS conversations (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    short_id   TEXT NOT NULL UNIQUE,
    title      TEXT NOT NULL,
    model      TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);`
	db, err := sharedsqlite.Open(filepath.Join(t.TempDir(), "legacy.sqlite"), legacySchema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	// The migration is idempotent.
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}

	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}
	if conversation.Public {
		t.Fatal("migrated conversations should default to private")
	}
	updated, err := setConversationPublic(db, conversation.ShortID, true)
	if err != nil || updated == nil || !updated.Public {
		t.Fatalf("shared = %#v, %v", updated, err)
	}
}

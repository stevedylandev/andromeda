package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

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

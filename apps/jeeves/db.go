package main

import (
	"database/sql"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
)

const schema = store.Schema

func openDatabase(path string) (*sql.DB, error) {
	return store.Open(path)
}

type (
	Conversation = store.Conversation
	Message      = store.Message
	Attachment   = store.Attachment
)

func listConversations(db *sql.DB) ([]Conversation, error) {
	return store.ListConversations(db)
}

func getConversation(db *sql.DB, shortID string) (*Conversation, error) {
	return store.GetConversation(db, shortID)
}

func createConversation(db *sql.DB, model string) (*Conversation, error) {
	return store.CreateConversation(db, model)
}

func updateConversationModel(db *sql.DB, id int64, model string) error {
	return store.UpdateConversationModel(db, id, model)
}

func renameConversation(db *sql.DB, shortID, title string) (*Conversation, error) {
	return store.RenameConversation(db, shortID, title)
}

func setConversationPublic(db *sql.DB, shortID string, public bool) (*Conversation, error) {
	return store.SetConversationPublic(db, shortID, public)
}

func deleteConversation(db *sql.DB, shortID string) (bool, error) {
	return store.DeleteConversation(db, shortID)
}

func listMessages(db *sql.DB, conversationID int64, includeData bool) ([]Message, error) {
	return store.ListMessages(db, conversationID, includeData)
}

func getMessage(db *sql.DB, id int64) (*Message, error) {
	return store.GetMessage(db, id)
}

func createMessage(db *sql.DB, conversationID int64, role, content, reasoning string, attachments []Attachment) (*Message, error) {
	return store.CreateMessage(db, conversationID, role, content, reasoning, attachments)
}

func conversationTitle(content string, attachments []Attachment) string {
	return store.ConversationTitle(content, attachments)
}

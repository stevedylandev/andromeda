package main

import (
	"database/sql"
	"testing"

	sharedsqlite "github.com/stevedylandev/andromeda/pkg/sqlite"
)

func openLibraryTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sharedsqlite.Open("file:library-test?mode=memory&cache=shared", booksSchema)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func sp(s string) *string { return &s }
func ip(i int) *int       { return &i }

func TestBookCRUDSearchSettingsAndGoogleHelpers(t *testing.T) {
	db := openLibraryTestDB(t)
	defer db.Close()
	id, err := insertBook(db, NewBook{GoogleID: sp("gid"), Title: "Dune", Authors: "Frank Herbert", ISBN: sp("123"), CoverURL: sp("https://cover"), Notes: sp("note"), CurrentPage: ip(120), TotalPages: ip(350), Status: statusWishlist})
	if err != nil {
		t.Fatal(err)
	}
	book, err := getBook(db, id)
	if err != nil || book == nil || book.Title != "Dune" || book.GoogleID == nil || *book.GoogleID != "gid" {
		t.Fatalf("book %#v err %v", book, err)
	}
	if book.CurrentPage == nil || *book.CurrentPage != 120 || book.TotalPages == nil || *book.TotalPages != 350 {
		t.Fatalf("page progress not stored: %#v", book)
	}
	if err := updateBookDetails(db, id, "Dune", "Frank Herbert", "123", "https://cover", "updated", statusReading, ip(180), ip(350)); err != nil {
		t.Fatal(err)
	}
	book, _ = getBook(db, id)
	if book.Status != statusReading || book.Notes == nil || *book.Notes != "updated" {
		t.Fatalf("updated book %#v", book)
	}
	if book.CurrentPage == nil || *book.CurrentPage != 180 || book.TotalPages == nil || *book.TotalPages != 350 {
		t.Fatalf("page progress not updated: %#v", book)
	}
	// Clearing both fields should null the columns out again.
	if err := updateBookDetails(db, id, "Dune", "Frank Herbert", "123", "https://cover", "updated", statusReading, nil, nil); err != nil {
		t.Fatal(err)
	}
	book, _ = getBook(db, id)
	if book.CurrentPage != nil || book.TotalPages != nil {
		t.Fatalf("page progress should be cleared: %#v", book)
	}
	books, err := listBooks(db, "reading")
	if err != nil || len(books) != 1 || books[0].ID != id {
		t.Fatalf("filtered %#v err %v", books, err)
	}
	books, err = searchBooks(db, "herbert")
	if err != nil || len(books) != 1 {
		t.Fatalf("search %#v err %v", books, err)
	}
	if err := deleteBook(db, id); err != nil {
		t.Fatal(err)
	}
	if got, err := getBook(db, id); err != nil || got != nil {
		t.Fatalf("deleted %#v err %v", got, err)
	}

	if _, ok, err := getSetting(db, "missing"); err != nil || ok {
		t.Fatalf("missing setting ok=%v err=%v", ok, err)
	}
	if err := setSetting(db, "category_label.shelf", "Book Pile"); err != nil {
		t.Fatal(err)
	}
	labels, err := getCategoryLabels(db)
	if err != nil {
		t.Fatal(err)
	}
	if labels.Shelf != "Book Pile" || labels.Read == "" || labels.Reading == "" || labels.Wishlist == "" {
		t.Fatalf("labels %#v", labels)
	}

	if !isISBNChars("123456789X") || isISBNChars("123ABC") {
		t.Fatal("isbn char validation failed")
	}
}

// legacyBooksSchema mirrors the pre-wishlist schema, whose CHECK constraint
// only allowed ('read','reading','want'). The page columns are included
// because main.go adds them via ALTER TABLE at boot, before any insert.
const legacyBooksSchema = `
CREATE TABLE IF NOT EXISTS books (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    google_id     TEXT UNIQUE,
    ol_key        TEXT,
    title         TEXT NOT NULL,
    authors       TEXT NOT NULL,
    isbn          TEXT,
    cover_url     TEXT,
    notes         TEXT,
    current_page  INTEGER,
    total_pages   INTEGER,
    status        TEXT NOT NULL CHECK (status IN ('read','reading','want')),
    added_at      INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_books_status_added ON books(status, added_at DESC);

CREATE TABLE IF NOT EXISTS quotes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    book_id    INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    page       TEXT,
    quote      TEXT NOT NULL,
    public     INTEGER NOT NULL DEFAULT 1,
    added_at   INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
`

func TestMigrateBookStatuses(t *testing.T) {
	db, err := sharedsqlite.Open("file:library-migrate-test?mode=memory&cache=shared", legacyBooksSchema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	wantID, err := insertBook(db, NewBook{Title: "Dune", Authors: "Frank Herbert", CurrentPage: ip(42), TotalPages: ip(300), Status: "want"})
	if err != nil {
		t.Fatal(err)
	}
	readID, err := insertBook(db, NewBook{Title: "Emma", Authors: "Jane Austen", Status: "read"})
	if err != nil {
		t.Fatal(err)
	}
	qid, err := insertQuote(db, NewQuote{BookID: wantID, Quote: "Fear is the mind-killer."})
	if err != nil {
		t.Fatal(err)
	}
	if err := setSetting(db, "category_label.want", "Book Pile"); err != nil {
		t.Fatal(err)
	}

	if err := migrateBookStatuses(db); err != nil {
		t.Fatal(err)
	}
	// Running it again on the migrated schema should be a no-op.
	if err := migrateBookStatuses(db); err != nil {
		t.Fatal(err)
	}

	b, err := getBook(db, wantID)
	if err != nil || b == nil || b.Status != statusShelf {
		t.Fatalf("want should be remapped to shelf: %#v err %v", b, err)
	}
	if b.CurrentPage == nil || *b.CurrentPage != 42 || b.TotalPages == nil || *b.TotalPages != 300 {
		t.Fatalf("page progress should survive the rebuild: %#v", b)
	}
	b, err = getBook(db, readID)
	if err != nil || b == nil || b.Status != statusRead {
		t.Fatalf("read should be preserved: %#v err %v", b, err)
	}
	q, err := getQuote(db, qid)
	if err != nil || q == nil {
		t.Fatalf("quote should survive the rebuild: %#v err %v", q, err)
	}
	// The new category must now be accepted (the rebuilt CHECK covers it).
	if _, err := insertBook(db, NewBook{Title: "Wish Book", Authors: "Someone", Status: statusWishlist}); err != nil {
		t.Fatalf("wishlist insert after migration: %v", err)
	}
	// A custom 'want' label should move to the 'shelf' key.
	if _, ok, err := getSetting(db, "category_label.want"); err != nil || ok {
		t.Fatalf("old label key should be gone: ok=%v err=%v", ok, err)
	}
	labels, err := getCategoryLabels(db)
	if err != nil {
		t.Fatal(err)
	}
	if labels.Shelf != "Book Pile" {
		t.Fatalf("custom want label should carry over to shelf: %#v", labels)
	}
}

func TestQuoteCRUDFilterAndCascade(t *testing.T) {
	db := openLibraryTestDB(t)
	defer db.Close()

	duneID, err := insertBook(db, NewBook{Title: "Dune", Authors: "Frank Herbert", Status: "read"})
	if err != nil {
		t.Fatal(err)
	}
	emmaID, err := insertBook(db, NewBook{Title: "Emma", Authors: "Jane Austen", Status: "read"})
	if err != nil {
		t.Fatal(err)
	}

	// Create (defaults to public).
	qid, err := insertQuote(db, NewQuote{BookID: duneID, Page: sp("12"), Quote: "Fear is the mind-killer."})
	if err != nil {
		t.Fatal(err)
	}
	q, err := getQuote(db, qid)
	if err != nil || q == nil || q.BookID != duneID || q.Quote != "Fear is the mind-killer." || !q.Public {
		t.Fatalf("get quote %#v err %v", q, err)
	}
	if q.Page == nil || *q.Page != "12" {
		t.Fatalf("page %#v", q.Page)
	}

	// Edit (all fields incl. book and page clearing).
	if err := updateQuote(db, qid, NewQuote{BookID: emmaID, Quote: "Changed quote."}); err != nil {
		t.Fatal(err)
	}
	q, _ = getQuote(db, qid)
	if q == nil || q.BookID != emmaID || q.Quote != "Changed quote." || q.Page != nil {
		t.Fatalf("updated quote %#v", q)
	}

	// Private quotes are excluded from public listing.
	private := false
	privID, err := insertQuote(db, NewQuote{BookID: emmaID, Quote: "secret quote.", Public: &private})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := listQuotes(db, true); err != nil || len(got) != 1 || !got[0].Public {
		t.Fatalf("public list %#v err %v", got, err)
	}
	all, err := listQuotes(db, false)
	if err != nil || len(all) != 2 {
		t.Fatalf("all list %#v err %v", all, err)
	}
	// Joined metadata should come along.
	for _, qb := range all {
		if qb.BookTitle == "" || qb.BookAuthors == "" {
			t.Fatalf("quote with book missing join data: %#v", qb)
		}
	}

	// listQuotesForBook filters by book and respects publicOnly.
	got, err := listQuotesForBook(db, emmaID, false)
	if err != nil || len(got) != 2 {
		t.Fatalf("book quotes %#v err %v", got, err)
	}
	pub, err := listQuotesForBook(db, emmaID, true)
	if err != nil || len(pub) != 1 || pub[0].ID != qid {
		t.Fatalf("public book quotes %#v err %v", pub, err)
	}

	// Delete.
	if err := deleteQuote(db, privID); err != nil {
		t.Fatal(err)
	}
	if got, err := getQuote(db, privID); err != nil || got != nil {
		t.Fatalf("deleted quote %#v err %v", got, err)
	}

	// Deleting a book cascades its quotes.
	if err := deleteBook(db, emmaID); err != nil {
		t.Fatal(err)
	}
	if got, err := getQuote(db, qid); err != nil || got != nil {
		t.Fatalf("quote should cascade-delete with book: %#v err %v", got, err)
	}
}

func TestQuoteOrdering(t *testing.T) {
	db := openLibraryTestDB(t)
	defer db.Close()

	duneID, err := insertBook(db, NewBook{Title: "Dune", Authors: "Frank Herbert", Status: "read"})
	if err != nil {
		t.Fatal(err)
	}
	emmaID, err := insertBook(db, NewBook{Title: "Emma", Authors: "Jane Austen", Status: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := insertQuote(db, NewQuote{BookID: emmaID, Quote: "Emma quote "}); err != nil {
		t.Fatal(err)
	}
	if _, err := insertQuote(db, NewQuote{BookID: duneID, Page: sp("1"), Quote: "dune p1 "}); err != nil {
		t.Fatal(err)
	}
	if _, err := insertQuote(db, NewQuote{BookID: duneID, Page: sp("2"), Quote: "dune p2 "}); err != nil {
		t.Fatal(err)
	}

	all, err := listQuotes(db, false)
	if err != nil || len(all) != 3 {
		t.Fatalf("list %#v err %v", all, err)
	}
	// Books grouped alphabetically: Dune before Emma.
	if all[0].BookTitle != "Dune" || all[2].BookTitle != "Emma" {
		t.Fatalf("group order wrong: %#v", all)
	}
	// Within a book, page order ascending.
	if all[0].Page == nil || *all[0].Page != "1" || all[1].Page == nil || *all[1].Page != "2" {
		t.Fatalf("page order wrong: %#v", all)
	}
}

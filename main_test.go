package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "books.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func newTestServer(store *Store) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/books", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			listBooksHandler(store, w, r)
		case http.MethodPost:
			createBookHandler(store, w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/books/", func(w http.ResponseWriter, r *http.Request) {
		id, ok := bookID(r.URL.Path, w)
		if !ok {
			return
		}
		switch r.Method {
		case http.MethodGet:
			getBookHandler(store, w, id)
		case http.MethodPut:
			updateBookHandler(store, w, r, id)
		case http.MethodDelete:
			deleteBookHandler(store, w, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	return httptest.NewServer(mux)
}

func decodeBooks(t *testing.T, resp *http.Response) []Book {
	t.Helper()
	defer resp.Body.Close()
	var books []Book
	if err := json.NewDecoder(resp.Body).Decode(&books); err != nil {
		t.Fatalf("decode books: %v", err)
	}
	return books
}

func decodeBook(t *testing.T, resp *http.Response) Book {
	t.Helper()
	defer resp.Body.Close()
	var book Book
	if err := json.NewDecoder(resp.Body).Decode(&book); err != nil {
		t.Fatalf("decode book: %v", err)
	}
	return book
}

func TestHealth(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestListSeedBooks(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	resp, err := http.Get(server.URL + "/books")
	if err != nil {
		t.Fatalf("GET /books: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, want 200", resp.StatusCode)
	}
	books := decodeBooks(t, resp)
	if len(books) != 3 {
		t.Fatalf("got %d seed books, want 3", len(books))
	}
}

func TestGetBookAnd404(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	resp, err := http.Get(server.URL + "/books/1")
	if err != nil {
		t.Fatalf("GET /books/1: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d, want 200", resp.StatusCode)
	}
	book := decodeBook(t, resp)
	if book.Title != "The Coffee Road" {
		t.Fatalf("title = %q, want %q", book.Title, "The Coffee Road")
	}

	resp, err = http.Get(server.URL + "/books/999")
	if err != nil {
		t.Fatalf("GET /books/999: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing book status = %d, want 404", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Get(server.URL + "/books/abc")
	if err != nil {
		t.Fatalf("GET /books/abc: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad id status = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestCreateBookAndPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "books.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	server := newTestServer(store)
	defer server.Close()

	body := `{"title":"New Book","author":"Jane Doe","publication":"Test, 2025","price":15.5,"stock":7}`
	resp, err := http.Post(server.URL+"/books", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST /books: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", resp.StatusCode)
	}
	created := decodeBook(t, resp)
	if created.ID != 4 {
		t.Fatalf("created id = %d, want 4", created.ID)
	}

	// Reload from the same file: the new book must still be there.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if _, found := reloaded.Get(4); !found {
		t.Fatal("created book was not saved to disk")
	}
}

func TestCreateValidation(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	cases := []string{
		`{"author":"Jane Doe","price":10,"stock":1}`,
		`{"title":"No Author","price":10,"stock":1}`,
		`{"title":"Bad Price","author":"Jane Doe","price":-5,"stock":1}`,
		`{"title":"Bad Stock","author":"Jane Doe","price":10,"stock":-1}`,
	}
	for _, body := range cases {
		resp, err := http.Post(server.URL+"/books", "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatalf("POST /books: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid book %s: status = %d, want 400", body, resp.StatusCode)
		}
		resp.Body.Close()
	}

	resp, err := http.Post(server.URL+"/books", "application/json", bytes.NewBufferString(`{not json`))
	if err != nil {
		t.Fatalf("POST bad json: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json status = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestUpdateAndDelete(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	client := server.Client()
	body := `{"title":"Updated Title","author":"Amina Yusuf","publication":"Addis Press, 2023","price":20,"stock":3}`
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/books/1", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("PUT /books/1: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d, want 200", resp.StatusCode)
	}
	updated := decodeBook(t, resp)
	if updated.Title != "Updated Title" || updated.ID != 1 {
		t.Fatalf("updated book = %+v, want title Updated Title with id 1", updated)
	}

	req, _ = http.NewRequest(http.MethodPut, server.URL+"/books/999", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("PUT /books/999: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("update missing status = %d, want 404", resp.StatusCode)
	}
	resp.Body.Close()

	req, _ = http.NewRequest(http.MethodDelete, server.URL+"/books/2", nil)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("DELETE /books/2: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Get(server.URL + "/books/2")
	if err != nil {
		t.Fatalf("GET deleted book: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted book status = %d, want 404", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestSearch(t *testing.T) {
	server := newTestServer(newTestStore(t))
	defer server.Close()

	resp, err := http.Get(server.URL + "/books?q=coffee")
	if err != nil {
		t.Fatalf("GET /books?q=coffee: %v", err)
	}
	books := decodeBooks(t, resp)
	if len(books) != 1 || books[0].Title != "The Coffee Road" {
		t.Fatalf("search coffee = %+v, want only The Coffee Road", books)
	}

	resp, err = http.Get(server.URL + "/books?q=ABEBE")
	if err != nil {
		t.Fatalf("GET /books?q=ABEBE: %v", err)
	}
	books = decodeBooks(t, resp)
	if len(books) != 1 || books[0].Author != "Abebe Kebede" {
		t.Fatalf("search author = %+v, want only Abebe Kebede", books)
	}

	resp, err = http.Get(server.URL + "/books?q=nothing-here")
	if err != nil {
		t.Fatalf("GET /books?q=nothing-here: %v", err)
	}
	books = decodeBooks(t, resp)
	if len(books) != 0 {
		t.Fatalf("search no match = %d books, want 0", len(books))
	}
}

func TestStoreEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "books.json")
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore empty file: %v", err)
	}
	if len(store.List()) != 3 {
		t.Fatalf("empty file seeded %d books, want 3", len(store.List()))
	}
}

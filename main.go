package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9010"
	}
	bookFile := os.Getenv("BOOKS_FILE")
	if bookFile == "" {
		bookFile = "books.json"
	}

	store, err := NewStore(bookFile)
	if err != nil {
		log.Fatalf("cannot open book store: %v", err)
	}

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

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("bookstore listening on port %s", port)
	log.Fatal(server.ListenAndServe())
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// bookID takes the id out of a path like /books/3.
// It writes a 400 itself and returns false when the id is bad.
func bookID(path string, w http.ResponseWriter) (int, bool) {
	idText := strings.TrimPrefix(path, "/books/")
	if idText == "" || strings.Contains(idText, "/") {
		writeError(w, http.StatusBadRequest, "bad book id")
		return 0, false
	}
	id, err := strconv.Atoi(idText)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad book id")
		return 0, false
	}
	return id, true
}

func listBooksHandler(store *Store, w http.ResponseWriter, r *http.Request) {
	books := store.Search(r.URL.Query().Get("q"))
	writeJSON(w, http.StatusOK, books)
}

func getBookHandler(store *Store, w http.ResponseWriter, id int) {
	book, found := store.Get(id)
	if !found {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func createBookHandler(store *Store, w http.ResponseWriter, r *http.Request) {
	var book Book
	if err := json.NewDecoder(r.Body).Decode(&book); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	created, err := store.Create(book)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func updateBookHandler(store *Store, w http.ResponseWriter, r *http.Request, id int) {
	var book Book
	if err := json.NewDecoder(r.Body).Decode(&book); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	updated, found, err := store.Update(id, book)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func deleteBookHandler(store *Store, w http.ResponseWriter, id int) {
	deleted, err := store.Delete(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete book")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

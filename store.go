package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

// Book is one book in the shop.
type Book struct {
	ID          int     `json:"id"`
	Title       string  `json:"title"`
	Author      string  `json:"author"`
	Publication string  `json:"publication"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
}

// Store keeps the books in memory and saves them to a JSON file
// (books.json by default) so they are still there after a restart.
// A plain file is enough for a small project like this: it needs no
// database server and no password in the code.
type Store struct {
	mu     sync.Mutex
	path   string
	books  []Book
	nextID int
}

// NewStore loads books from path, or seeds a few books when the file
// does not exist yet.
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.books = seedBooks()
			s.nextID = len(s.books) + 1
			return s, s.saveLocked()
		}
		return nil, fmt.Errorf("read store file: %w", err)
	}
	if len(data) == 0 {
		s.books = seedBooks()
		s.nextID = len(s.books) + 1
		return s, s.saveLocked()
	}

	var books []Book
	if err := json.Unmarshal(data, &books); err != nil {
		return nil, fmt.Errorf("parse store file: %w", err)
	}
	s.books = books
	for _, b := range books {
		if b.ID >= s.nextID {
			s.nextID = b.ID + 1
		}
	}
	return s, nil
}

func seedBooks() []Book {
	return []Book{
		{ID: 1, Title: "The Coffee Road", Author: "Amina Yusuf", Publication: "Addis Press, 2023", Price: 12.50, Stock: 10},
		{ID: 2, Title: "Learning Go", Author: "Abebe Kebede", Publication: "Tech Books, 2024", Price: 25.00, Stock: 5},
		{ID: 3, Title: "Stories of the Highlands", Author: "Sara Tesfaye", Publication: "Addis Press, 2022", Price: 9.99, Stock: 0},
	}
}

// saveLocked writes the current books to disk through a temporary
// file, so a crash mid-write cannot leave a half-written file.
// Callers must hold s.mu.
func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.books, "", "  ")
	if err != nil {
		return fmt.Errorf("encode books: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write store file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

func (s *Store) List() []Book {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Book, len(s.books))
	copy(out, s.books)
	return out
}

// Search returns books whose title or author contains q
// (case-insensitive). An empty q returns every book.
func (s *Store) Search(q string) []Book {
	s.mu.Lock()
	defer s.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		out := make([]Book, len(s.books))
		copy(out, s.books)
		return out
	}
	var out []Book
	for _, b := range s.books {
		if strings.Contains(strings.ToLower(b.Title), q) ||
			strings.Contains(strings.ToLower(b.Author), q) {
			out = append(out, b)
		}
	}
	return out
}

func (s *Store) Get(id int) (Book, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.books {
		if b.ID == id {
			return b, true
		}
	}
	return Book{}, false
}

// Create checks the book, gives it the next ID and saves it.
func (s *Store) Create(b Book) (Book, error) {
	if err := validateBook(b); err != nil {
		return Book{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b.ID = s.nextID
	s.nextID++
	s.books = append(s.books, b)
	if err := s.saveLocked(); err != nil {
		return Book{}, err
	}
	return b, nil
}

// Update replaces the book with the given id, keeping its ID.
// It returns false when no book with that id exists.
func (s *Store) Update(id int, b Book) (Book, bool, error) {
	if err := validateBook(b); err != nil {
		return Book{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, item := range s.books {
		if item.ID == id {
			b.ID = id
			s.books[i] = b
			if err := s.saveLocked(); err != nil {
				return Book{}, false, err
			}
			return b, true, nil
		}
	}
	return Book{}, false, nil
}

// Delete removes the book with the given id.
// It returns false when no book with that id exists.
func (s *Store) Delete(id int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, item := range s.books {
		if item.ID == id {
			s.books = append(s.books[:i], s.books[i+1:]...)
			return true, s.saveLocked()
		}
	}
	return false, nil
}

func validateBook(b Book) error {
	if strings.TrimSpace(b.Title) == "" {
		return fmt.Errorf("title is required")
	}
	if strings.TrimSpace(b.Author) == "" {
		return fmt.Errorf("author is required")
	}
	if b.Price < 0 {
		return fmt.Errorf("price cannot be negative")
	}
	if b.Stock < 0 {
		return fmt.Errorf("stock cannot be negative")
	}
	return nil
}

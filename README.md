# go-bookstore

I made a small bookstore app in Go. You can add books, see them all, search by title or author, change them, and delete them. Each book has a title, an author, where it was published, a price, and how many copies are in stock.

The books are saved in a file, so they are still there when you restart it. There is no database to set up and no password in the code.

To run it, you need Go, then type go run . in your terminal. The server runs on port 9010, and you can see the books at localhost:9010/books. It starts with three books already in it, so you can try it right away.

I wrote tests for it too, and they all pass. You can run them with go test ./...

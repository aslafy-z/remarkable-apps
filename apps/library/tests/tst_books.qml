import QtQuick 2.15
import QtTest 1.2
import "../ui" as App

// The flat book list: filters, sorts and the author index.
Item {
    width: 1404
    height: 1872

    App.Main {
        id: app
        base: "http://127.0.0.1:9"
    }

    TestCase {
        name: "Books"

        readonly property var books: [
            { id: "1", kind: "book", title: "Dune", authors: ["Frank Herbert"] },
            { id: "2", kind: "book", title: "L'Étranger", authors: ["Albert Camus"] },
            { id: "3", kind: "book", title: "Le Messie de Dune", authors: ["Frank Herbert"], series: "Dune", position: "2" },
            { id: "4", kind: "book", title: "1984", authors: ["George Orwell"] }
        ]

        function ids(list) { return list.map(function (b) { return b.id; }).join(","); }

        function test_newest_keeps_the_catalog_order() {
            compare(ids(app.filterBooks(books, "recent", "", "")), "1,2,3,4");
        }

        function test_sort_by_author_uses_the_last_name() {
            compare(ids(app.filterBooks(books, "author", "", "")), "2,1,3,4");
        }

        function test_sort_by_title() {
            compare(ids(app.filterBooks(books, "title", "", "")), "4,1,2,3");
        }

        function test_search_ignores_case_and_accents() {
            compare(ids(app.filterBooks(books, "recent", "", "etranger")), "2");
            compare(ids(app.filterBooks(books, "recent", "", "dune herbert")), "1,3");
        }

        function test_author_filter() {
            compare(ids(app.filterBooks(books, "recent", "Frank Herbert", "")), "1,3");
            compare(ids(app.filterBooks(books, "recent", "Frank Herbert", "messie")), "3");
        }

        function test_author_index() {
            var rows = app.authorsOf(books);
            compare(rows.map(function (r) { return r.title + " " + r.count; }).join(", "),
                    "Albert Camus 1, Frank Herbert 2, George Orwell 1");
            compare(rows[0].kind, "author");
        }
    }
}

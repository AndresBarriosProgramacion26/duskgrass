# Starter tasks

Each is small, can be checked without a Windows PC, and is one pull request.

## 1. Show times the way the computer does
Times are always 12-hour ("3 PM"). Follow the computer's own 12 or 24-hour setting, in `web/page.js` (`clock`), `web/power.js` and `web/phone.js`.
Done when a page test shows both forms and `sh test/check.sh` passes.

## 2. Group numbers the way the computer does
Spreadsheet answers group digits the Indian way (`en-IN` in `web/sheet.js`) on every computer. Use the computer's own locale.
Done when `test/parts-sheet.js` checks two locales and passes.

## 3. Test the reading of Steam's library files
`vdf` and `first` in `pcmap/system.go` can only be tested on Windows. Move them to a file that builds everywhere and test them with made-up files, including a broken one and a missing one.
Done when `go test ./pcmap` runs those tests on Linux.

## 4. Test more of the spreadsheet questions
`go test -cover ./askdata` covers about 40%. Add tests for the paths that are not run yet, with made-up tables.
Done when it covers 60% or more and no existing code changed to get there.

## 5. Test more of the phone and container guests
`go test -cover ./guests` covers about 40%. Add tests with a stand-in for the outside programs.
Done when it covers 60% or more.

//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"field/after"
	"field/convert"
	"field/fetch"
	"field/queue"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* Making new files from chosen ones (package convert) and downloading (package fetch). Both show in the same strip as
   other long work, and nothing of either runs when there is nothing to do. */

// chosen is what is chosen on the Files page, which "these" means when something is asked for in words.
var chosen struct {
	sync.Mutex
	dir   string
	names []string
}

func setChosen(dir string, names []string) error {
	chosen.Lock()
	chosen.dir, chosen.names = "", nil // a choice that can't be taken must not leave the one before in force
	chosen.Unlock()
	if len(names) > 500 {
		return errors.New("That is too many files at once. Choose up to 500")
	}
	for _, n := range names {
		if _, _, err := oneFile(dir, n); err != nil {
			return err
		}
	}
	chosen.Lock()
	chosen.dir, chosen.names = dir, names
	chosen.Unlock()
	return nil
}

func engines() convert.Engines {
	first := func(paths ...string) string {
		for _, p := range paths {
			if filepath.IsAbs(p) && exists(p) {
				return p
			}
		}
		return ""
	}
	found, _ := exec.LookPath("ffmpeg")
	return convert.Engines{
		Signature: signatureFile(),
		// winget's link is looked for too, because a program installed just now is not on this one's path yet
		FFmpeg: first(beside("tools", "ffmpeg.exe"), found, filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", "ffmpeg.exe")),
		Office: first(filepath.Join(os.Getenv("ProgramFiles"), "LibreOffice", "program", "soffice.exe")),
		// its installer does not put it on the path
		Tesseract: first(filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR", "tesseract.exe"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Tesseract-OCR", "tesseract.exe")),
		Prepare: func(c *exec.Cmd) {
			c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
		},
	}
}

// signatureFile is the picture of the person's signature. A test run apart has its own.
func signatureFile() string { return data("signature" + apart + ".png") }

// owners are the things only the person may ask for, never an AI: they take a password or put the person's name to a paper.
var owners = map[string]bool{"lock": true, "unlock": true, "sign": true, "signature": true, "forget-signature": true}

var errOwner = errors.New("Signing and passwords are yours alone. Choose the PDF on the Files page and ask there")

var makingWords = map[string]string{"one-pdf": "Making one PDF", "convert": "Converting", "rotate": "Turning the pages", "remove-pages": "Removing pages", "take-pages": "Taking out pages", "split": "Splitting into pages", "smaller": "Making it smaller", "stamp": "Stamping it", "resize": "Resizing", "read": "Reading the words", "searchable": "Making it searchable", "lock": "Adding a password", "unlock": "Removing the password", "sign": "Signing", "signature": "Keeping your signature"}

// makePlan shows which files an AI from outside would work on, and works on those even if others are chosen meanwhile.
func makePlan(h *hub, words string) (q yes.Question, run func() error, err error) {
	op, files, err := h.toMake(words)
	if err == nil && owners[op.Do] {
		err = errOwner
	}
	if err != nil {
		return q, nil, err
	}
	title := makingWords[op.Do]
	if op.Do == "convert" {
		title += " to " + strings.ToUpper(op.To)
	}
	q = yes.Question{Title: "Make a new file from the chosen ones like this?", Lines: []string{title}, Yes: "Make it"}
	for i, f := range files {
		if i == 5 {
			q.Lines = append(q.Lines, "and "+strconv.Itoa(len(files)-i)+" more")
			break
		}
		q.Lines = append(q.Lines, filepath.Base(f))
	}
	return q, func() error { makeOf(op, files); return nil }, nil
}

// makeFrom makes what the words ask for from the chosen files. This is the way an AI comes.
func (h *hub) makeFrom(words string) error {
	op, files, err := h.toMake(words)
	if err == nil && owners[op.Do] {
		err = errOwner
	}
	if err == nil {
		makeOf(op, files)
	}
	return err
}

// makeMine is the person's own way, from the page, and the only one that signs or takes a password.
func (h *hub) makeMine(words, secret string) error {
	op, files, err := h.toMake(words)
	if err != nil {
		return err
	}
	op.Secret = secret
	switch {
	case op.Do == "forget-signature":
		if !exists(signatureFile()) {
			return errors.New("There is no signature kept")
		}
		_, err = fileJob{What: "delete", Dir: filepath.Dir(signatureFile()), Names: []string{filepath.Base(signatureFile())}}.do()
		return err
	case (op.Do == "lock" || op.Do == "unlock") && secret == "":
		return errors.New("Type the password in the box on the Files page")
	}
	makeOf(op, files)
	return nil
}

func (h *hub) toMake(words string) (op convert.Op, files []string, err error) {
	h.mu.Lock()
	hide := h.set.Hide
	h.mu.Unlock()
	if hide {
		return op, nil, errors.New("Details are hidden. Show them first")
	}
	op, err = convert.Parse(words)
	if err != nil {
		return op, nil, err
	}
	if op.Do == "forget-signature" {
		return op, nil, nil
	}
	chosen.Lock()
	dir, names := chosen.dir, chosen.names
	chosen.Unlock()
	// "my last screenshot" is that one, and "this screenshot" is it too when nothing is chosen
	if convert.NamesScreenshot(words) || len(names) == 0 && strings.Contains(strings.ToLower(words), "screenshot") {
		shots, err := windows.KnownFolderPath(windows.FOLDERID_Screenshots, 0)
		if err != nil {
			return op, nil, errors.New("Windows did not say where Screenshots is")
		}
		shot := convert.Newest(shots)
		if shot == "" {
			return op, nil, errors.New("There is no screenshot in " + shots)
		}
		return op, []string{shot}, nil
	}
	if len(names) == 0 {
		return op, nil, errors.New("Choose the files on the Files page first, then ask again")
	}
	for _, n := range names {
		p, _, err := oneFile(dir, n)
		if err != nil {
			return op, nil, err
		}
		files = append(files, p)
	}
	return op, files, nil
}

func makeOf(op convert.Op, files []string) {
	title := makingWords[op.Do]
	if op.Do == "convert" {
		title += " to " + strings.ToUpper(op.To)
	}
	pace, size := "make."+op.Do, int64(0)
	if op.Do == "convert" {
		pace += "." + strings.ToLower(op.To)
	}
	for _, f := range files {
		if i, err := os.Stat(f); err == nil {
			size += i.Size()
		}
	}
	jobs.startAs(pace, size, title, filepath.Dir(files[0]), func(ctx context.Context, progress func(int64, int64)) (outcome, error) {
		defer debug.FreeOSMemory()
		r, err := convert.Run(ctx, engines(), op, files, progress)
		return outcome{r.Note, r.Made, made("make", r.Made...)}, err // what was finished before a stop can be undone too
	})
}

// made keeps the step that takes new files back, to the Recycle Bin.
func made(what string, files ...string) int {
	s := step{what: what}
	for _, f := range files {
		if t, ok := leftAt("", f); ok {
			s.list = append(s.list, t)
		}
	}
	return keepStep(s)
}

// planAfter reads what should happen with a download once it is there, such as "to mp3" or "put it in Business".
func planAfter(words string) (line string, run func(file string), err error) {
	words = after.Words(words)
	if place := after.Place(words); place != "" {
		for _, p := range ownPlaces() {
			if strings.EqualFold(p.Name, place) {
				line = "Then it goes to " + p.Name + ", " + p.Path
				if p.Cloud {
					line += ". Google Drive uploads it"
				}
				return line, func(file string) {
					dir, name := filepath.Split(file)
					jobs.start("Moving "+name, dir, func(context.Context, func(int64, int64)) (outcome, error) {
						id, err := fileJob{What: "move", Dir: dir, Names: []string{name}, To: p.Path}.do()
						if err != nil {
							return outcome{}, err
						}
						if id == 0 {
							return outcome{}, errors.New(name + " is still in Downloads")
						}
						return outcome{name + " is in " + p.Name, []string{filepath.Join(p.Path, name)}, id}, nil
					})
				}, nil
			}
		}
		return "", nil, errors.New("There is no place called " + place + " in your list. Nothing was downloaded")
	}
	op, err := convert.Parse(words)
	if err != nil {
		return "", nil, err
	}
	return "Then: " + words, func(file string) { makeOf(op, []string{file}) }, nil
}

var downloader = sync.OnceValues(func() (*fetch.Manager, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return nil, errors.New("Windows did not say where Downloads is")
	}
	fetch.Mark = func(file, note string) { os.WriteFile(file+zone, []byte(note), 0o644) }
	return &fetch.Manager{Dir: dir, State: data("downloads" + apart + ".json"), Room: freeRoom}, nil
})

// downloadPlan asks before a download, with where it is from and how large it is. name is an address, or the file of a
// download that stopped. look is false for an address an outside AI chose: nothing at all is sent to it before the yes,
// because the address itself could carry something away.
func downloadPlan(look bool) func(*hub, string) (yes.Question, func() error, error) {
	return func(_ *hub, name string) (yes.Question, func() error, error) { return planDownload(name, look) }
}

func planDownload(name string, look bool) (q yes.Question, run func() error, err error) {
	m, err := downloader()
	if err != nil {
		return q, nil, err
	}
	name = strings.TrimSpace(name)
	var then, after string
	old, resume := m.Unfinished(name)
	if address, rest, more := strings.Cut(name, " "); !resume && more && !strings.HasSuffix(name, ".crdownload") {
		after = rest
		if then, _, err = planAfter(rest); err != nil {
			return q, nil, err
		}
		name = address
		old, resume = m.Unfinished(name)
	}
	if resume {
		name = old.URL
	} else if strings.HasSuffix(name, ".crdownload") {
		return q, nil, errors.New("That download was not started here, so carry it on in the browser")
	}
	address, err := fetch.Address(name)
	if err != nil {
		if !strings.Contains(name, "://") {
			address, err = fetch.Address("https://" + name)
		}
		if err != nil || !strings.Contains(name, ".") {
			return q, nil, fetch.ErrAddress
		}
	}
	u, _ := url.Parse(address)
	file := fetch.Safe(path.Base(u.Path))
	if old, resume = m.Unfinished(address); resume {
		file = old.Name
	}
	if file == "" {
		file = "a file"
	}
	size, from := int64(0), u.Hostname()
	if look {
		size, from = download(context.Background(), address)
	}
	q = yes.Question{Title: "Download " + file + "?", Yes: "Download it", Lines: []string{"From " + from}}
	if resume {
		q.Title, q.Yes = "Carry on downloading "+file+"?", "Carry on"
		if i, err := os.Stat(old.File); err == nil {
			q.Lines = append(q.Lines, sizeWords(i.Size())+" is here already")
		}
	}
	switch {
	case !look:
		q.Lines = append(q.Lines, shownAddress(address), "How large it is can only be asked after your yes")
	case size >= 300<<20:
		q.Lines = append(q.Lines, sizeWords(size)+". That is a large download, so check that you are on the right network")
	case size > 0:
		q.Lines = append(q.Lines, sizeWords(size))
	default:
		q.Lines = append(q.Lines, "It doesn't say how large it is")
	}
	if u.Scheme == "http" {
		q.Lines = append(q.Lines, "The address is not a secure one, so it could be changed on the way")
	}
	if then != "" {
		q.Lines = append(q.Lines, then)
	}
	return q, func() error {
		// a large one, or one that does not say how large, waits its turn: for a game to end, or for the person's connection
		if size == 0 || size >= queue.Large {
			b, err := json.Marshal(downloadArgs{address, after})
			if err != nil {
				return err
			}
			return later.Add(queue.Item{Kind: "download", Key: address, Title: "Downloading " + file, Args: b, Size: size, Pausable: true})
		}
		jobs.startAs(paceOf(queue.Item{Kind: "download"}, networkNow().Metered), 0, "Downloading "+file, m.Dir, func(ctx context.Context, progress func(int64, int64)) (outcome, error) {
			return getFile(ctx, m, address, after, progress)
		})
		return nil
	}, nil
}

// getFile downloads one file and then does with it what was asked.
func getFile(ctx context.Context, m *fetch.Manager, address, after string, progress func(int64, int64)) (outcome, error) {
	defer debug.FreeOSMemory()
	var next func(file string)
	if after != "" {
		var err error
		if _, next, err = planAfter(after); err != nil {
			return outcome{}, err
		}
	}
	to, err := m.Get(ctx, address, progress)
	if err != nil {
		return outcome{}, err
	}
	out := outcome{filepath.Base(to) + " is in Downloads", []string{to}, made("download", to)}
	if next != nil {
		next(to)
	}
	return out, nil
}

func (h *hub) toolRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool) {
	mux.HandleFunc("POST /make", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct {
			Dir   string   `json:"dir"`
			Names []string `json:"names"`
			Words string   `json:"words"` // empty only tells what is chosen
			// a password, for lock and unlock; it is kept nowhere
			Secret string `json:"secret"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		err := setChosen(b.Dir, b.Names)
		if err == nil && b.Words != "" {
			err = h.makeMine(b.Words, b.Secret)
		}
		if err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
}

// shownAddress is an address as a question shows it: all of it, so that nothing can ride along unseen at its end. One longer than
// an AI may send is marked as cut.
func shownAddress(address string) string {
	if r := []rune(address); len(r) > 2000 {
		return string(r[:1500]) + " … (" + strconv.Itoa(len(r)-2000) + " characters not shown) … " + string(r[len(r)-500:])
	}
	return address
}

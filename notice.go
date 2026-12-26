//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"field/inbox"

	"golang.org/x/sys/windows"
)

/* The notifications other programs left with Windows, so that Duskgrass can show them itself. They are read through Windows' own
   list (UserNotificationListener), kept only in memory, never logged and never given to an AI. */

type Notice struct {
	ID    uint32 `json:"id"`
	App   string `json:"app"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Time  int64  `json:"time"`
	Opens bool   `json:"opens,omitempty"` // its program can be opened from here
	app   string
}
type noticeView struct {
	Can bool `json:"can"` // Windows lets Duskgrass read them
	inbox.View
	Played int    `json:"played,omitempty"` // of the rows, how many came during the stretch that just ended
	During string `json:"during,omitempty"` // what that was: "full screen", "your call" or "focus time"
	Held   bool   `json:"held,omitempty"`   // a game, a call or a focus time goes on, so the bar says nothing but protection's
	Own    int    `json:"own,omitempty"`    // finished jobs and offers of help, which are on the list too
	Kept   int    `json:"kept,omitempty"`   // lines under Cleared earlier, so an open page reads them again when that changes
}

var notices struct {
	sync.Mutex
	list   []Notice
	orders chan func(listener *object) // for the thread that holds the list
	denied bool                        // Windows was asked and said no
}

// securityWaiting is set while Windows' protection has something to say, which is never held back.
var securityWaiting atomic.Bool

var combase = windows.NewLazySystemDLL("combase.dll")

func winText(s string) (h uintptr) {
	u, _ := windows.UTF16FromString(s)
	call(combase.NewProc("WindowsCreateString"), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h
}

func freeText(h uintptr) { call(combase.NewProc("WindowsDeleteString"), h) }

// said reads the text that method n of o gives.
func (o *object) said(n int) string {
	var h uintptr
	if !o.call(n, uintptr(unsafe.Pointer(&h))) || h == 0 {
		return ""
	}
	defer freeText(h)
	var size uint32
	p, ok := call(combase.NewProc("WindowsGetStringRawBuffer"), h, uintptr(unsafe.Pointer(&size)))
	if !ok || p == 0 || size == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), size))
}

// give returns the object that method n of o gives, or nil.
func (o *object) give(n int, a ...uintptr) *object {
	var x *object
	ok := false
	switch len(a) { // written out, so that the address of x is taken in the call itself
	case 0:
		ok = o.call(n, uintptr(unsafe.Pointer(&x)))
	case 1:
		ok = o.call(n, a[0], uintptr(unsafe.Pointer(&x)))
	}
	if !ok {
		return nil
	}
	return x
}

// wait gives the result of something Windows does in the background.
func wait(op *object) *object {
	if op == nil {
		return nil
	}
	defer op.call(2)
	id, _ := windows.GUIDFromString("{00000036-0000-0000-C000-000000000046}")
	info := op.give(0, uintptr(unsafe.Pointer(&id)))
	if info == nil {
		return nil
	}
	defer info.call(2)
	for range 300 {
		var state int32
		if !info.call(7, uintptr(unsafe.Pointer(&state))) || state > 1 {
			return nil
		}
		if state == 1 {
			return op.give(8)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func readNotice(u *object) (n Notice, ok bool) {
	u.call(8, uintptr(unsafe.Pointer(&n.ID)))
	var at int64 // tenths of microseconds since 1601
	u.call(9, uintptr(unsafe.Pointer(&at)))
	n.Time = at/10000 - 11644473600000
	if i := u.give(7); i != nil {
		n.app = i.said(7)
		if d := i.give(8); d != nil {
			n.App = d.said(6)
			d.call(2)
		}
		i.call(2)
	}
	what := u.give(6)
	if what == nil {
		return n, false
	}
	defer what.call(2)
	look := what.give(8)
	if look == nil {
		return n, false
	}
	defer look.call(2)
	kind := winText("ToastGeneric")
	defer freeText(kind)
	form := look.give(9, kind)
	if form == nil {
		return n, false
	}
	defer form.call(2)
	texts := form.give(11)
	if texts == nil {
		return n, false
	}
	defer texts.call(2)
	var count uint32
	texts.call(7, uintptr(unsafe.Pointer(&count)))
	var l []string
	for i := range min(count, 6) {
		if t := texts.give(6, uintptr(i)); t != nil {
			if s := strings.TrimSpace(t.said(6)); s != "" {
				l = append(l, s)
			}
			t.call(2)
		}
	}
	if len(l) == 0 {
		return n, n.App != ""
	}
	n.Title, n.Text = l[0], strings.Join(l[1:], "\n")
	return n, true
}

// whole says that none was left out for being too many.
func readNotices(from *object) (l []Notice, whole, ok bool) {
	all := wait(from.give(10, 1))
	if all == nil {
		return nil, false, false
	}
	defer all.call(2)
	var count uint32
	all.call(7, uintptr(unsafe.Pointer(&count)))
	for i := range min(count, 60) {
		if u := all.give(6, uintptr(i)); u != nil {
			if n, ok := readNotice(u); ok {
				l = append(l, n)
			}
			u.call(2)
		}
	}
	slices.SortStableFunc(l, func(a, b Notice) int { return int(min(1, max(-1, b.Time-a.Time))) })
	return l, count <= 60, true
}

// noticeRules are the person's choices about senders. A test keeps them in memory only.
var noticeRules struct {
	sync.Mutex
	inbox.Rules
	read bool
}

func rulesNow() inbox.Rules { // with noticeRules locked
	if !noticeRules.read {
		noticeRules.read = true
		if apart == "" {
			json.Unmarshal(small(data("notices.json")), &noticeRules.Rules)
		}
		if noticeRules.First == nil {
			noticeRules.First = map[string]bool{}
		}
		if noticeRules.Quiet == nil {
			noticeRules.Quiet = map[string]bool{}
		}
		if noticeRules.Later == nil {
			noticeRules.Later = map[string]int64{}
		}
	}
	return noticeRules.Rules
}

func noticeEntries(l []Notice) []inbox.Entry {
	all := make([]inbox.Entry, len(l))
	for i, n := range l {
		all[i] = inbox.Entry{ID: n.ID, Key: n.app, App: n.App, Title: n.Title, Text: n.Text, Time: n.Time, Opens: n.Opens}
	}
	return all
}

func arrangeNotices(l []Notice, now time.Time) inbox.View {
	all := noticeEntries(l)
	noticeRules.Lock()
	defer noticeRules.Unlock()
	return inbox.Arrange(all, rulesNow(), now)
}

// ruleNotice keeps a choice about one sender. words is first, quiet, usual or later, then the sender.
func ruleNotice(words string) error {
	what, key, ok := strings.Cut(words, " ")
	if !ok || key == "" || len(key) > 300 {
		return errUnknown
	}
	if inbox.Security(key) {
		return errors.New("Windows' security messages always stay at the top")
	}
	noticeRules.Lock()
	defer noticeRules.Unlock()
	r := rulesNow()
	switch what {
	case "first":
		delete(r.Quiet, key)
		r.First[key] = true
	case "quiet":
		delete(r.First, key)
		r.Quiet[key] = true
	case "usual":
		delete(r.First, key)
		delete(r.Quiet, key)
		delete(r.Later, key)
	case "later":
		r.Later[key] = time.Now().Add(time.Hour).UnixMilli()
	case "back": // everything put off comes back; the sender named is not looked at
		clear(r.Later)
	default:
		return errUnknown
	}
	if apart == "" {
		b, _ := json.Marshal(r)
		if err := writeFile(data("notices.json"), b); err != nil {
			return errors.New("That choice could not be kept")
		}
	}
	lookAtNotices()
	return nil
}

// lookAtNotices has the watching thread read the list at once.
func lookAtNotices() {
	notices.Lock()
	orders := notices.orders
	notices.Unlock()
	if orders != nil {
		select {
		case orders <- func(*object) {}:
		default:
		}
	}
}

// watchNotices looks every few seconds while a page or the bar shows them. Windows tells only packaged apps when there is a new one.
func (h *hub) watchNotices() {
	runtime.LockOSThread() // for good: this thread keeps the list
	call(combase.NewProc("RoInitialize"), 1)
	id, _ := windows.GUIDFromString("{FF6123CF-4386-4AA3-B73D-B804E5B63B23}")
	name := winText("Windows.UI.Notifications.Management.UserNotificationListener")
	var maker *object
	r, ok := call(combase.NewProc("RoGetActivationFactory"), name, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&maker)))
	freeText(name)
	var from *object
	if ok && int32(r) >= 0 && maker != nil {
		from = maker.give(6)
	}
	orders := make(chan func(*object), 4)
	notices.Lock()
	notices.orders = orders
	notices.Unlock()
	asked := false
	var before []inbox.Entry // the last whole reading
	seen := false
	for {
		now := time.Now()
		if h.listing() || keepingCleared() { // cleared ones are kept also while nothing shows them
			var state int32
			if from != nil {
				from.call(7, uintptr(unsafe.Pointer(&state)))
				if state == 0 && !asked { // Windows has not been asked yet; it may show its own question
					asked = true
					if op := from.give(6); op != nil {
						op.call(2)
					}
				}
			}
			v := noticeView{Can: state == 1}
			var list []Notice
			if v.Can {
				if l, whole, ok := readNotices(from); ok {
					if whole {
						entries := noticeEntries(l)
						if seen {
							sawNotices(before, entries)
						}
						before, seen = entries, true
					}
					known := map[string]bool{}
					for _, a := range installedApps() {
						known[strings.ToLower(a.id)] = true
					}
					for i := range l {
						l[i].Opens = known[strings.ToLower(l[i].app)]
					}
					list = l
				}
			}
			notices.Lock()
			notices.list, notices.denied = list, state == 2
			notices.Unlock()
			v.View, v.Own, v.Kept = arrangeNotices(list, now), len(cameUp()), keptLines()
			securityWaiting.Store(v.Security || unprotected())
			v.Held = holding()
			if from, during, ok := cameDuring(); ok {
				v.Played, v.During = v.View.Since(from.UnixMilli()), during
			}
			h.send("notices", v)
		}
		select {
		case f := <-orders:
			f(from)
		case <-time.After(3 * time.Second):
		}
	}
}

var errNotice = errors.New("That notification is gone already")

// clearNotice takes the named ones off Windows' list too: one id, or several with commas. They go one by one, because
// Windows refuses its "clear everything" to a program without a package of its own, and it would also take unseen ones.
func clearNotice(names string) error {
	var ids []uint32
	for _, n := range strings.Split(names, ",") {
		id, err := strconv.ParseUint(n, 10, 32)
		if err != nil || len(ids) >= 60 {
			return errUnknown
		}
		ids = append(ids, uint32(id))
	}
	notices.Lock()
	orders := notices.orders
	notices.Unlock()
	if orders == nil {
		return errNotice
	}
	f := func(l *object) {
		for _, id := range ids {
			if l != nil {
				l.call(13, uintptr(id))
			}
		}
	}
	select {
	case orders <- f:
	case <-time.After(time.Second):
		return errNotice
	}
	return nil
}

// openNotice opens the program that sent it. Windows doesn't let another program press the notification itself.
func openNotice(name string) error {
	id, err := strconv.ParseUint(name, 10, 32)
	if err != nil {
		return errUnknown
	}
	notices.Lock()
	i := slices.IndexFunc(notices.list, func(n Notice) bool { return uint64(n.ID) == id })
	var n Notice
	if i >= 0 {
		n = notices.list[i]
	}
	notices.Unlock()
	if i < 0 {
		return errNotice
	}
	for _, a := range installedApps() {
		if strings.EqualFold(a.id, n.app) {
			return startAny(a.name)
		}
	}
	return errors.New(n.App + " can't be opened from here")
}

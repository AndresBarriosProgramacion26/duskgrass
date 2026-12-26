//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/yes"
)

/* Bluetooth: what is connected, what is near and wants to be, and pairing with it. Looking around stops as soon as the page
   is left, because it takes air from Wi-Fi and from headphones that play. */

const (
	kindInfo2    = "{F156A638-7997-48D9-A10C-269D46533F48}"
	kindPairing2 = "{F68612FD-0AEE-4328-85CC-1C742BB1790D}"
	endpoint     = 5 // a device as seen through the air
)

// airs are the two kinds of Bluetooth, each with the part of Windows that knows how to look for it.
var airs = [2][2]string{
	{"Windows.Devices.Bluetooth.BluetoothDevice", "{C29E8E2F-4E14-4477-AA1B-B8B47E5B7ECE}"},
	{"Windows.Devices.Bluetooth.BluetoothLEDevice", "{5F12C06B-3BAC-43E8-AD16-563271BD41C2}"},
}

// airDevice is one device on the page.
type airDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on,omitempty"` // connected now
}

type airView struct {
	Radio   string      `json:"radio"` // on, off, or none
	Known   []airDevice `json:"known"`
	Near    []airDevice `json:"near"`
	Looking bool        `json:"looking"`       // still in the first look around
	Pairing string      `json:"pairing"`       // the device being connected
	Type    string      `json:"type"`          // a number to type on the device itself
	Pin     bool        `json:"pin,omitempty"` // the device has a number that has to be typed here
}

var air struct {
	sync.Mutex
	near    map[string]*object // what the watchers see, by its number in Windows
	names   map[string]string
	stop    func()
	seen    time.Time // when the page last asked
	first   int       // watchers that are still in their first look around
	known   []airDevice
	radio   string
	read    time.Time
	reading bool
	pairing string
	show    string
	pin     chan string
	cancel  context.CancelFunc
}

var airOnce sync.Once

// airReady lets every thread of Duskgrass use these parts of Windows. It stays so until Duskgrass ends.
func airReady() {
	airOnce.Do(func() {
		var token uintptr
		call(combase.NewProc("CoIncrementMTAUsage"), uintptr(unsafe.Pointer(&token)))
	})
}

// ends waits until something Windows does in the background is over. op stays the caller's.
func ends(ctx context.Context, op *object) bool {
	info := op.as("{00000036-0000-0000-C000-000000000046}")
	if info == nil {
		return false
	}
	defer info.release()
	for {
		switch info.number(7) {
		case 0:
		case 1:
			return true
		default:
			return false
		}
		select {
		case <-ctx.Done():
			info.call(9)
			return false
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func inTime(d time.Duration) context.Context {
	ctx, stop := context.WithTimeout(context.Background(), d)
	time.AfterFunc(d+time.Second, stop)
	return ctx
}

// each gives f every thing in the list that op finds.
func each(ctx context.Context, op *object, f func(*object)) bool {
	if op == nil {
		return false
	}
	defer op.release()
	if !ends(ctx, op) {
		return false
	}
	l := op.give(8)
	if l == nil {
		return false
	}
	defer l.release()
	for i := range min(l.number(7), 200) {
		if o := l.give(6, uintptr(i)); o != nil {
			f(o)
			o.release()
		}
	}
	return true
}

// airFilter is Windows' own description of what to look for. method 6 takes paired or not, method 7 connected or not.
func airFilter(kind [2]string, method int, yes uintptr) uintptr {
	f := factory(kind[0], kind[1])
	if f == nil {
		return 0
	}
	defer f.release()
	var h uintptr
	if !f.call(method, yes, uintptr(unsafe.Pointer(&h))) {
		return 0
	}
	return h
}

func deviceMaker() *object {
	return factory("Windows.Devices.Enumeration.DeviceInformation", "{493B4F34-A84F-45FD-9167-15D1CB1BD1F9}")
}

// airFind gives f every device that Windows already knows and that fits the filter.
func airFind(method int, f func(*object)) {
	maker := deviceMaker()
	if maker == nil {
		return
	}
	defer maker.release()
	for _, kind := range airs {
		filter := airFilter(kind, method, 1)
		if filter == 0 {
			continue
		}
		var op *object
		maker.call(8, filter, 0, endpoint, uintptr(unsafe.Pointer(&op)))
		freeText(filter)
		each(inTime(8*time.Second), op, f)
	}
}

// airRadio finds the Bluetooth radio and says if it is on, off or none. With set, it is switched.
func airRadio(set string) (state string, err error) {
	state = "none"
	f := factory("Windows.Devices.Radios.Radio", "{5FB6A12E-67CB-46AE-AAE9-65919F86EFF4}")
	if f == nil {
		return state, nil
	}
	defer f.release()
	if set != "" {
		if op := f.give(9); op != nil {
			ends(inTime(5*time.Second), op)
			op.release()
		}
	}
	each(inTime(3*time.Second), f.give(6), func(r *object) {
		if r = r.as("{252118DF-B33E-416A-875F-1CF38AE2D83E}"); r == nil {
			return
		}
		defer r.release()
		if r.number(11) != 3 { // another kind of radio
			return
		}
		if set != "" {
			to, op := uintptr(2), (*object)(nil)
			if set == "on" {
				to = 1
			}
			if r.call(6, to, uintptr(unsafe.Pointer(&op))) && op != nil {
				if !ends(inTime(8*time.Second), op) || op.number(8) != 1 {
					err = errors.New("Windows did not let Duskgrass switch Bluetooth")
				}
				op.release()
			}
		}
		if state = "off"; r.number(9) == 1 {
			state = "on"
		}
	})
	return state, err
}

// airRead reads what is known, in the background, because Windows can take a few seconds for it.
func airRead() { // with air locked
	if air.reading || time.Since(air.read) < 4*time.Second {
		return
	}
	air.reading = true
	go func() {
		airReady()
		radio, _ := airRadio("")
		on, l := map[string]bool{}, []airDevice{}
		if radio == "on" {
			airFind(7, func(o *object) { on[o.said(6)] = true })
		}
		if radio != "none" {
			airFind(6, func(o *object) { l = append(l, airDevice{o.said(6), strings.TrimSpace(o.said(7)), on[o.said(6)]}) })
		}
		air.Lock()
		defer air.Unlock()
		air.radio, air.known, air.read, air.reading = radio, tidyAir(l), time.Now(), false
	}()
}

// tidyAir leaves out what has no name and the second kind of a device that has both.
func tidyAir(l []airDevice) []airDevice {
	low := func(d airDevice) bool { return strings.HasPrefix(d.ID, "BluetoothLE#") }
	out := []airDevice{}
	for _, d := range l {
		twin := func(o airDevice) bool { return o.Name == d.Name && !low(o) }
		if d.Name == "" || low(d) && slices.ContainsFunc(l, twin) {
			continue
		}
		if !low(d) { // either one counts as connected
			d.On = d.On || slices.ContainsFunc(l, func(o airDevice) bool { return o.Name == d.Name && low(o) && o.On })
		}
		out = append(out, d)
	}
	slices.SortStableFunc(out, func(a, b airDevice) int {
		if a.On != b.On {
			return map[bool]int{true: -1, false: 1}[a.On]
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

/* ---------- what is near ---------- */

func airWatch() { // with air locked
	if air.stop != nil || air.radio != "on" {
		return
	}
	air.near, air.names, air.first = map[string]*object{}, map[string]string{}, 0
	maker := deviceMaker()
	if maker == nil {
		return
	}
	defer maker.release()
	var stops []func()
	for _, kind := range airs {
		filter := airFilter(kind, 6, 0)
		if filter == 0 {
			continue
		}
		var w *object
		maker.call(9, filter, 0, endpoint, uintptr(unsafe.Pointer(&w)))
		freeText(filter)
		if w == nil {
			continue
		}
		if stop := follow(w); stop != nil {
			stops = append(stops, stop)
			air.first++
		}
	}
	air.stop = func() {
		for _, f := range stops {
			f()
		}
	}
	go func() { // nobody looks at the page any more
		for {
			time.Sleep(time.Second)
			air.Lock()
			if time.Since(air.seen) > 5*time.Second && air.pairing == "" {
				stop, near := air.stop, air.near
				air.stop, air.near, air.names, air.first = nil, nil, nil, 0
				air.Unlock()
				stop()
				for _, o := range near {
					o.release()
				}
				return
			}
			air.Unlock()
		}
	}()
}

// follow keeps air.near as w sees it. Windows calls these from threads of its own.
func follow(w *object) (stop func()) {
	const changed = "{906F1254-79AD-54FC-93C4-CDB99B437899}"
	once := sync.Once{}
	hears := []*delegate{
		whenTold("{03C5A07B-990C-5D09-B0B8-5734EAA38222}", func(_, d *object) {
			id, name := d.said(6), strings.TrimSpace(d.said(7))
			air.Lock()
			defer air.Unlock()
			if air.near == nil || air.near[id] != nil {
				return
			}
			d.call(1) // it is kept
			air.near[id], air.names[id] = d, name
		}),
		whenTold(changed, func(_, u *object) {
			id := u.said(6)
			air.Lock()
			defer air.Unlock()
			if d := air.near[id]; d != nil {
				d.call(12, uintptr(unsafe.Pointer(u)))
				air.names[id] = strings.TrimSpace(d.said(7)) // it often comes a moment after the device
			}
		}),
		whenTold(changed, func(_, u *object) {
			id := u.said(6)
			air.Lock()
			defer air.Unlock()
			if d := air.near[id]; d != nil && id != air.pairing {
				delete(air.near, id)
				delete(air.names, id)
				d.release()
			}
		}),
		whenTold("{9234630F-1FF4-54F6-9E3F-AC20369B7725}", func(_, _ *object) {
			once.Do(func() {
				air.Lock()
				defer air.Unlock()
				air.first = max(0, air.first-1)
			})
		}),
	}
	tokens := make([]int64, len(hears))
	for i, d := range hears {
		w.call(6+2*i, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&tokens[i])))
	}
	stop = func() {
		w.call(17)
		for i := range hears {
			w.call(7+2*i, uintptr(tokens[i]))
			hears[i].letGo()
		}
		w.release()
	}
	if !w.call(16) {
		stop()
		return nil
	}
	return stop
}

func airLook(look bool) airView {
	air.Lock()
	defer air.Unlock()
	airRead()
	for until := time.Now().Add(6 * time.Second); air.read.IsZero() && time.Now().Before(until); { // only the first time
		air.Unlock()
		time.Sleep(50 * time.Millisecond)
		air.Lock()
	}
	if look {
		air.seen = time.Now()
		airWatch()
	}
	v := airView{Radio: air.radio, Known: slices.Clone(air.known), Looking: air.first > 0, Pairing: air.pairing, Type: air.show, Pin: air.pin != nil}
	l := []airDevice{}
	for id, name := range air.names {
		if !slices.ContainsFunc(air.known, func(d airDevice) bool { return d.ID == id }) {
			l = append(l, airDevice{ID: id, Name: name})
		}
	}
	v.Near = tidyAir(l)
	if v.Known == nil {
		v.Known = []airDevice{}
	}
	return v
}

/* ---------- pairing ---------- */

const (
	justYes = 1 << iota
	typeThere
	typeHere
	sameNumber
)

// airPair connects a device that was seen near. It takes as long as the person needs.
func airPair(ctx context.Context, id string) error {
	air.Lock()
	d, name := air.near[id], air.names[id]
	if d == nil || air.pairing != "" {
		defer air.Unlock()
		if d == nil {
			return errors.New("That device is not near any more")
		}
		return errors.New("Another device is being connected")
	}
	if apart != "" {
		defer air.Unlock()
		return errTest
	}
	d.call(1)
	ctx, stop := context.WithTimeout(ctx, 90*time.Second)
	air.pairing, air.cancel = id, stop
	air.Unlock()
	defer func() {
		stop()
		d.release()
		air.Lock()
		air.pairing, air.show, air.pin, air.cancel, air.read = "", "", nil, nil, time.Time{}
		air.Unlock()
	}()
	failed := errors.New("Windows did not start connecting it")
	custom := pairingOf(d, 7)
	if custom == nil {
		return failed
	}
	defer custom.release()
	hear := whenTold("{FA65231F-4178-5DE1-B2CC-03E22D7702B4}", func(_, ask *object) {
		later := ask.give(11)
		ask.call(1)
		go func() { // Windows waits until later is told that the answer is there
			answerPair(ctx, ask, name)
			if later != nil {
				later.call(6)
				later.release()
			}
			ask.release()
		}()
	})
	defer hear.letGo()
	var token int64
	if !custom.call(9, uintptr(unsafe.Pointer(hear)), uintptr(unsafe.Pointer(&token))) {
		return failed
	}
	defer custom.call(10, uintptr(token))
	op := custom.give(6, justYes|typeThere|typeHere|sameNumber)
	if op == nil {
		return failed
	}
	defer op.release()
	if !ends(ctx, op) {
		if ctx.Err() == context.Canceled {
			return errors.New("Stopped. It is not connected")
		}
		return errors.New(name + " did not answer. Put it in pairing mode and try again")
	}
	result := op.give(8)
	if result == nil {
		return failed
	}
	defer result.release()
	return pairError(name, result.number(6))
}

// pairError puts Windows' answer in plain words.
func pairError(name string, status int32) error {
	switch status {
	case 0, 3: // connected, or it was already
		return nil
	case 4, 14, 17:
		return errors.New("Stopped. It is not connected")
	case 5:
		return errors.New(name + " is connected to too many others already")
	case 9:
		return errors.New("The numbers did not match. Try again")
	case 12:
		return errors.New("Windows did not allow it")
	}
	return errors.New(name + " did not answer. Put it in pairing mode and try again")
}

// pairingOf gives method n of what Windows keeps about pairing with d.
func pairingOf(d *object, n int) *object {
	two := d.as(kindInfo2)
	if two == nil {
		return nil
	}
	defer two.release()
	p := two.give(7)
	if p == nil {
		return nil
	}
	defer p.release()
	p2 := p.as(kindPairing2)
	if p2 == nil {
		return nil
	}
	defer p2.release()
	return p2.give(n)
}

func answerPair(ctx context.Context, ask *object, name string) {
	switch ask.number(7) {
	case justYes: // the person chose this device a moment ago
		ask.call(9)
	case typeThere:
		pin := ask.said(8)
		air.Lock()
		air.show = pin
		air.Unlock()
		ask.call(9)
	case typeHere:
		c := make(chan string, 1)
		air.Lock()
		air.pin = c
		air.Unlock()
		select {
		case pin := <-c:
			h := winText(pin)
			ask.call(10, h)
			freeText(h)
		case <-ctx.Done():
		}
	case sameNumber:
		q := yes.Question{Title: "Does " + name + " show " + ask.said(8) + "?", Yes: "Yes, the same", Lines: []string{"If the number is another one, something else is trying to connect"}}
		if ok, _ := questions.Wait(ctx, q); ok {
			ask.call(9)
		}
	}
}

func forgetAirPlan(_ *hub, id string) (q yes.Question, run func() error, err error) {
	air.Lock()
	i := slices.IndexFunc(air.known, func(d airDevice) bool { return d.ID == id })
	var d airDevice
	if i >= 0 {
		d = air.known[i]
	}
	air.Unlock()
	if i < 0 {
		return q, nil, errors.New("That device is not connected to this PC")
	}
	q = yes.Question{Title: "Remove " + d.Name + "?", Yes: "Remove it", Lines: []string{"This PC forgets it. To use it here again, connect it as a new device"}}
	if d.On {
		q.Lines = append(q.Lines, "It is connected now, and stops working at once")
	}
	return q, func() error { return forgetAir(d) }, nil
}

func forgetAir(d airDevice) error {
	if apart != "" {
		return errTest
	}
	airReady()
	gone := false
	airFind(6, func(o *object) { // both kinds of one device go together
		if !sameAir(o.said(6), d.ID) {
			return
		}
		op := pairingOf(o, 9)
		if op == nil {
			return
		}
		defer op.release()
		if !ends(inTime(15*time.Second), op) {
			return
		}
		if r := op.give(8); r != nil {
			gone = gone || r.number(6) <= 1
			r.release()
		}
	})
	air.Lock()
	air.read = time.Time{}
	air.Unlock()
	if !gone {
		return errors.New("Windows did not remove " + d.Name)
	}
	return nil
}

// sameAir tells if two numbers are of the same device: they end with its address.
func sameAir(a, b string) bool {
	i, j := strings.LastIndex(a, "-"), strings.LastIndex(b, "-")
	return i >= 0 && j >= 0 && strings.EqualFold(a[i:], b[j:])
}

func switchAir(name string) error {
	if name = strings.ToLower(strings.TrimSpace(name)); name != "on" && name != "off" {
		return errUnknown
	}
	if apart != "" {
		return errTest
	}
	airReady()
	on := []string{}
	if name == "off" {
		airFind(7, func(o *object) {
			if n := strings.TrimSpace(o.said(7)); n != "" && !slices.Contains(on, n) {
				on = append(on, n)
			}
		})
	}
	if len(on) == 0 {
		return turnAir(name)
	}
	_, err := questions.Ask(yes.Question{Title: "Turn Bluetooth off?", Yes: "Turn it off", // the mouse may be one of them
		Lines: []string{"This stops working until Bluetooth is on again: " + strings.Join(on, ", ")}}, func() error { return turnAir(name) })
	return err
}

func turnAir(name string) error {
	now, err := airRadio(name)
	if now == "none" {
		return errors.New("This PC has no Bluetooth")
	}
	air.Lock()
	air.radio, air.read = now, time.Time{}
	air.Unlock()
	return err
}

func airRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /bluetooth", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			airReady()
			give(w, airLook(r.URL.Query().Get("look") == "1"), nil)
		}
	})
	mux.HandleFunc("POST /bluetooth", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID, Pin, What string }
		if hidden(w) {
			return
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		var err error
		switch b.What {
		case "pair": // the answer comes when it is over
			airReady()
			err = airPair(r.Context(), b.ID)
		case "pin":
			air.Lock()
			if c := air.pin; c != nil && b.Pin != "" {
				c <- b.Pin
				air.pin = nil
			}
			air.Unlock()
		case "stop":
			air.Lock()
			if air.cancel != nil {
				air.cancel()
			}
			air.Unlock()
		default:
			err = errUnknown
		}
		if err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
}

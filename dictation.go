//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"field/dictate"
	"field/draw"
	"field/fetch"
	"field/hearkit"
	"field/yes"
)

/* Dictation into any program. Press Ctrl+Alt+D, talk, press it again; or hold it and let go. The words are turned into
   text on this PC, by Duskgrass-hear and the model in data\speech, and typed where the cursor is. The sound is held in
   memory only and wiped as soon as it is read, and nothing goes to the network. There is no keyboard hook: the shortcut is
   an ordinary registered one. It does not listen while a game or an anti-cheat runs, and never types into a password
   field or into a window other than the one the words were said to. */

const speechFrom = "https://huggingface.co/csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/resolve/47ae16ffe8296c615b38407145d645adf5f9e8c0/"

var speechFiles = []draw.File{
	{Name: "encoder.int8.onnx", URL: speechFrom + "encoder.int8.onnx", Sum: "269c3819b33395c9a85b68afa6378d76cb52ccb2f38cb9e657285c23e0a1ebe8", Size: 653312901},
	{Name: "decoder.int8.onnx", URL: speechFrom + "decoder.int8.onnx", Sum: "0222a86147299d4dee90edf95b6d13827edb42ad8b7c9cf0b2582f030937c0b5", Size: 11845274},
	{Name: "joiner.int8.onnx", URL: speechFrom + "joiner.int8.onnx", Sum: "cbd02f3696e9944970111fb439d9c3fd365a80374565f13f2b9c7007d253fc98", Size: 6355277},
	{Name: "tokens.txt", URL: speechFrom + "tokens.txt", Sum: "d58544679ea4bc6ac563d1f545eb7d474bd6cfa467f0a6e2c1dc1c7d37e3c35d", Size: 93939},
}

func speechDir() string    { return data("speech") }
func hearExe() string      { return data(filepath.Join("hear", hearkit.Engine)) }
func speechReady() bool    { l, _ := draw.Missing(speechDir(), speechFiles); return len(l) == 0 }
func dictationReady() bool { return hearkit.Has() && speechReady() }

var getSpeech = action{id: "speech-get", level: asks, plan: func(*hub, string) (q yes.Question, run func() error, err error) {
	_, size := draw.Missing(speechDir(), speechFiles)
	q = yes.Question{Title: "Download the speech model for dictation?", Yes: "Download it", Lines: []string{
		"From huggingface.co",
		sizeWords(size) + ". That is a large download, so check that you are on the right network",
		"NVIDIA's Parakeet, free to use. Speech is turned into text on this PC and the sound is not kept",
		"English and 24 other European languages. Hindi and Urdu are not among them",
	}}
	return q, func() error {
		jobs.startAs("download.model", 0, "Downloading the speech model", "", onlyWords(func(ctx context.Context, progress func(int64, int64)) (string, error) {
			defer debug.FreeOSMemory()
			m := &fetch.Manager{Dir: speechDir(), State: data("speech" + apart + ".json"), Room: freeRoom}
			if err := draw.Get(ctx, m, speechFiles, progress); err != nil {
				return "", err
			}
			return "Ready. Press Ctrl+Alt+D and talk", nil
		}))
		return nil
	}, nil
}}

var dictation struct {
	sync.Mutex
	h      *hub
	stop   chan bool // set while listening: true stops and types, false drops what was said
	busy   bool      // from the first word until the last is typed
	engine *speechEngine
	rest   *time.Timer // ends the engine, and frees the memory the model takes
}

// dictateKey is what the shortcut does: start, or stop and type.
func dictateKey() error {
	dictation.Lock()
	stop, busy := dictation.stop, dictation.busy
	dictation.Unlock()
	if stop != nil {
		stopListening(true)
		return nil
	}
	if busy {
		return nil
	}
	err := listen(windows.GetForegroundWindow(), 'D')
	if err != nil {
		caption.show(err.Error(), false, 4*time.Second)
	}
	return nil
}

// stopListening ends a dictation. typeIt says whether what was said is still wanted.
func stopListening(typeIt bool) {
	dictation.Lock()
	defer dictation.Unlock()
	if dictation.stop != nil {
		dictation.stop <- typeIt
		dictation.stop = nil
	}
}

// listen starts taking down what is said, for the window to. held is the shortcut's letter, so that letting go of it
// after a long hold stops too; 0 when a button started this.
func listen(to windows.HWND, held int) error {
	if gaming() {
		return errors.New("Dictation rests while a game is up")
	}
	if !hearkit.Has() {
		return errors.New("This build has no dictation engine")
	}
	if !speechReady() {
		if h := dictation.h; h != nil {
			ask(wmShow)
			if err := h.question("", getSpeech, "", false); err != nil {
				return err
			}
		}
		return errors.New("Dictation needs its speech model first")
	}
	if secret, err := secretField(); err != nil {
		return errors.New("Windows did not say what the cursor is in, so nothing is listening")
	} else if secret {
		return errors.New("Dictation stays out of password fields")
	}
	m, err := hearing()
	if err != nil {
		return err
	}
	stop := make(chan bool, 1)
	dictation.Lock()
	if dictation.busy {
		dictation.Unlock()
		m.close()
		return nil
	}
	dictation.stop, dictation.busy = stop, true
	if dictation.rest != nil {
		dictation.rest.Stop()
	}
	dictation.Unlock()
	go take(m, stop, to, held)
	return nil
}

// take runs one dictation from the first sound to the last typed letter.
func take(m ear, stop chan bool, to windows.HWND, held int) {
	defer debug.FreeOSMemory()
	defer func() {
		dictation.Lock()
		dictation.stop, dictation.busy = nil, false
		dictation.rest = time.AfterFunc(3*time.Minute, restEngine)
		dictation.Unlock()
	}()
	call(user32.NewProc("MessageBeep"), 0x40)

	// The engine starts and reads while the person is still talking.
	pieces := make(chan []int16, 64)
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		var r result
		e, err := startedEngine()
		r.err = err
		own := string(small(data("dictate-words.txt")))
		for p := range pieces {
			if r.err == nil && dictate.Spoken(p) {
				var t string
				if t, r.err = e.read(p); r.err == nil {
					r.text = dictate.Join(r.text, dictate.Tidy(t, own))
				}
			}
			clear(p)
		}
		done <- r
	}()

	var sound []int16
	start, looked := time.Now(), time.Now()
	holding, typeIt, why := held != 0, false, ""
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
listening:
	for {
		select {
		case typeIt = <-stop:
			break listening
		case <-tick.C:
		}
		fresh := m.take()
		sound = append(sound, fresh...)
		caption.show("Listening", true, 0)
		caption.loud(dictate.Level(fresh))
		if at := dictate.Cut(sound); at > 0 {
			pieces <- slices.Clone(sound[:at])
			sound = slices.Delete(sound, 0, at)
		}
		if holding && !keyDown(held) {
			holding = false
			if time.Since(start) > 600*time.Millisecond { // held, not tapped
				typeIt = true
				break listening
			}
		}
		if keyDown(0x1B) {
			why = "Dropped. Nothing was typed"
			break listening
		}
		if time.Since(start) > 5*time.Minute {
			typeIt = true
			break listening
		}
		if time.Since(looked) > 500*time.Millisecond {
			looked = time.Now()
			if gaming() {
				why = "Dictation stopped for the game"
				break listening
			}
		}
	}
	sound = append(sound, m.take()...)
	m.close()
	if typeIt {
		caption.show("Writing", false, 0)
		pieces <- slices.Clone(sound)
	}
	clear(sound)
	close(pieces)
	r := <-done
	switch {
	case why != "":
		caption.show(why, false, 2*time.Second)
	case !typeIt:
		caption.show("Dropped. Nothing was typed", false, 2*time.Second)
	case r.err != nil:
		restEngine()
		caption.show(r.err.Error(), false, 4*time.Second)
	case r.text == "":
		caption.show("Nothing was heard", false, 2*time.Second)
	default:
		if err := typeInto(to, r.text); err != nil {
			caption.show(err.Error(), false, 5*time.Second)
		} else {
			caption.show("", false, 0)
		}
	}
}

func dictationBusy() bool {
	dictation.Lock()
	defer dictation.Unlock()
	return dictation.busy
}

func keyDown(key int) bool {
	v, _ := call(user32.NewProc("GetAsyncKeyState"), uintptr(key))
	return v&0x8000 != 0
}

/* ---------- the engine ---------- */

type speechEngine struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

var errEngine = errors.New("The speech engine stopped. Nothing was typed")

func startedEngine() (*speechEngine, error) {
	dictation.Lock()
	e := dictation.engine
	dictation.Unlock()
	if e != nil {
		return e, nil
	}
	// the engine comes out of this program, and is compared with it each time before it runs
	if err := hearkit.Unpack(filepath.Dir(hearExe())); err != nil {
		return nil, errors.New("The speech engine could not be put in place. Nothing was typed")
	}
	c := exec.Command(hearExe(), speechDir())
	c.Dir = filepath.Dir(hearExe())
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
	in, err := c.StdinPipe()
	if err != nil {
		return nil, errEngine
	}
	out, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return nil, errEngine
	}
	e = &speechEngine{c, in, bufio.NewReader(out)}
	if _, err := e.line(); err != nil { // "ready"
		e.end()
		return nil, errEngine
	}
	dictation.Lock()
	dictation.engine = e
	dictation.Unlock()
	return e, nil
}

// line reads one answer, and gives up on an engine that has hung.
func (e *speechEngine) line() (text string, err error) {
	late := time.AfterFunc(time.Minute, func() { e.cmd.Process.Kill() })
	defer late.Stop()
	b, err := e.out.ReadBytes('\n')
	if err != nil {
		return "", errEngine
	}
	var a struct{ Text string }
	if json.Unmarshal(b, &a) != nil {
		return "", errEngine
	}
	return a.Text, nil
}

func (e *speechEngine) read(sound []int16) (string, error) {
	if binary.Write(e.in, binary.LittleEndian, uint32(len(sound))) != nil || binary.Write(e.in, binary.LittleEndian, sound) != nil {
		return "", errEngine
	}
	return e.line()
}

func (e *speechEngine) end() {
	e.in.Close()
	late := time.AfterFunc(3*time.Second, func() { e.cmd.Process.Kill() })
	e.cmd.Wait()
	late.Stop()
}

func restEngine() {
	dictation.Lock()
	e := dictation.engine
	if e == nil || dictation.stop != nil {
		dictation.Unlock()
		return
	}
	dictation.engine = nil
	dictation.Unlock()
	e.end()
}

/* ---------- the microphone, through the oldest and plainest interface Windows has for it ---------- */

var winmm = windows.NewLazySystemDLL("winmm.dll")

type waveHeader struct {
	data           uintptr
	size, recorded uint32
	user           uintptr
	flags, loops   uint32
	next, reserved uintptr
}

// ear is where the sound comes from: the microphone, or a recording in a test.
type ear interface {
	take() []int16
	close()
}

var hearing = func() (ear, error) {
	m, err := openMic()
	if err != nil {
		return nil, err
	}
	return m, nil
}

type mic struct {
	handle uintptr
	heads  [16]waveHeader
	sound  [16][1600]int16 // a tenth of a second each
	next   int
	pinned runtime.Pinner // Windows writes into these while Go runs on
}

var errMic = errors.New("The microphone could not be opened. Is one connected, and allowed in Windows' privacy settings?")

func openMic() (*mic, error) {
	format := struct {
		tag, channels        uint16
		rate, bytesPerSecond uint32
		align, bits, extra   uint16
	}{1, 1, dictate.Rate, dictate.Rate * 2, 2, 16, 0}
	m := &mic{}
	m.pinned.Pin(m)
	// 0xFFFFFFFF: whichever microphone Windows has as its own choice
	r, ok := call(winmm.NewProc("waveInOpen"), uintptr(unsafe.Pointer(&m.handle)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	if !ok || r != 0 {
		m.pinned.Unpin()
		return nil, errMic
	}
	for i := range m.heads {
		m.heads[i] = waveHeader{data: uintptr(unsafe.Pointer(&m.sound[i][0])), size: uint32(len(m.sound[i]) * 2)}
		m.queue(i)
	}
	if r, _ := call(winmm.NewProc("waveInStart"), m.handle); r != 0 {
		m.close()
		return nil, errMic
	}
	return m, nil
}

func (m *mic) queue(i int) {
	h, size := uintptr(unsafe.Pointer(&m.heads[i])), unsafe.Sizeof(m.heads[i])
	call(winmm.NewProc("waveInPrepareHeader"), m.handle, h, size)
	call(winmm.NewProc("waveInAddBuffer"), m.handle, h, size)
}

// take returns the sound that has come in since the last time, and gives the buffers back to Windows.
func (m *mic) take() (s []int16) {
	for range m.heads {
		h := &m.heads[m.next]
		if h.flags&1 == 0 { // not filled yet
			break
		}
		s = append(s, m.sound[m.next][:min(int(h.recorded/2), len(m.sound[m.next]))]...)
		call(winmm.NewProc("waveInUnprepareHeader"), m.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
		h.flags, h.recorded = 0, 0
		m.queue(m.next)
		m.next = (m.next + 1) % len(m.heads)
	}
	return s
}

func (m *mic) close() {
	if m.handle == 0 {
		return
	}
	call(winmm.NewProc("waveInReset"), m.handle)
	for i := range m.heads {
		call(winmm.NewProc("waveInUnprepareHeader"), m.handle, uintptr(unsafe.Pointer(&m.heads[i])), unsafe.Sizeof(m.heads[i]))
	}
	call(winmm.NewProc("waveInClose"), m.handle)
	m.handle = 0
	clear(m.sound[:])
	m.pinned.Unpin()
}

/* ---------- where the words go ---------- */

type automation struct{ methods *[64]uintptr }

// invoke calls method n of Windows' accessibility interface, whose lists are longer than object's.
//
//go:uintptrescapes
func (a *automation) invoke(n int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(a.methods[n], append([]uintptr{uintptr(unsafe.Pointer(a))}, args...)...)
	return int32(r) >= 0
}

// secretField says whether the cursor is in a password field: a classic text box by its style, and everything else by
// Windows' accessibility interface, which browsers and most programs answer. An error means it could not be told.
func secretField() (secret bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) == nil {
		defer windows.CoUninitialize()
	}
	var info struct {
		size, flags                                  uint32
		active, focus, capture, menu, move, caretWnd uintptr
		caret                                        [4]int32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _ := call(user32.NewProc("GetGUIThreadInfo"), 0, uintptr(unsafe.Pointer(&info))); r != 0 && info.focus != 0 {
		f := windows.HWND(info.focus)
		if strings.EqualFold(class(f), "Edit") { // a classic text box says it by itself
			return long(f, -16)&0x20 != 0, nil // ES_PASSWORD
		}
	}
	maker, _ := windows.GUIDFromString("{FF48DBA4-60EF-4201-AA87-54103EEF594E}")
	kind, _ := windows.GUIDFromString("{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}")
	var ui, at *automation
	r, ok := call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(&maker)), 0, 1, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&ui)))
	if !ok || int32(r) < 0 || ui == nil {
		return false, errors.New("no accessibility interface")
	}
	defer ui.invoke(2)
	if !ui.invoke(8, uintptr(unsafe.Pointer(&at))) || at == nil { // GetFocusedElement
		return false, errors.New("no focused element")
	}
	defer at.invoke(2)
	var password int32
	if !at.invoke(35, uintptr(unsafe.Pointer(&password))) { // CurrentIsPassword
		return false, errors.New("no answer")
	}
	return password != 0, nil
}

// typeInto types the words into the window to, if it is still in front and the cursor is not in a password field.
func typeInto(to windows.HWND, text string) error {
	// the shortcut's own keys must be up, or the letters would be read as shortcuts
	for i := 0; i < 100 && (keyDown(0x10) || keyDown(0x11) || keyDown(0x12) || keyDown(0x5B) || keyDown(0x5C)); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if windows.GetForegroundWindow() != to {
		return errors.New("The window changed, so nothing was typed. Say it again where you want it")
	}
	if gaming() {
		return errors.New("A game is up, so nothing was typed")
	}
	if secret, err := secretField(); err != nil || secret {
		return errors.New("Nothing was typed: the cursor may be in a password field")
	}
	switch class(to) { // a new line in a terminal would run what stands there
	case "ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS", "mintty", "VirtualConsoleClass":
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\n\n", " "), "\n", " ")
	}
	type input struct {
		kind      uint32
		_         uint32
		key, scan uint16
		flags     uint32
		_         [24]byte
	}
	var keys []input
	press := func(key, scan uint16, flags uint32) {
		keys = append(keys, input{kind: 1, key: key, scan: scan, flags: flags}, input{kind: 1, key: key, scan: scan, flags: flags | 2})
	}
	shift := func(up uint32) { keys = append(keys, input{kind: 1, key: 0x10, flags: up}) }
	for _, u := range utf16.Encode([]rune(text + " ")) {
		if u == '\n' { // Shift+Enter: a new line that sends nothing in a chat
			shift(0)
			press(0x0D, 0, 0)
			shift(2)
			continue
		}
		press(0, u, 4) // KEYEVENTF_UNICODE
	}
	for part := range slices.Chunk(keys, 200) {
		n, _ := call(user32.NewProc("SendInput"), uintptr(len(part)), uintptr(unsafe.Pointer(&part[0])), unsafe.Sizeof(part[0]))
		if int(n) != len(part) {
			return errors.New("Windows did not let Duskgrass type there")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

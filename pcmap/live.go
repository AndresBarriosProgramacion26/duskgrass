//go:build windows

package pcmap

import (
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* One reading of what runs now, for the map of everything. */

// Svc is one of Windows' services: what it cannot run without, and the program it is running as.
type Svc struct {
	Key, Name string
	App       string // the program, when it runs
	Running   bool
	Needs     []string // keys of other services
}

// Now is what runs at this moment.
type Now struct {
	Apps    []*App
	Conns   []Conn
	Listen  []Listen
	Volumes []Volume
	Svcs    []Svc
}

var liveMu sync.Mutex
var liveVolumes volumeCollector

// Live reads what runs now. Program names and ids only: no command lines.
func Live() Now {
	liveMu.Lock()
	defer liveMu.Unlock()
	c := procCollector{cores: runtime.NumCPU(), last: time.Time{}}
	apps, owner := c.apps(nil, nil)
	conns, listen := connections(owner, nil)
	return Now{apps, conns, listen, liveVolumes.read(), allServices(owner)}
}

func allServices(owner map[uint32]string) (out []Svc) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE|windows.SC_MANAGER_CONNECT)
	if err != nil {
		return
	}
	defer windows.CloseServiceHandle(h)
	var need, n uint32
	b := make([]byte, 256<<10)
	for range 4 {
		var resume uint32
		if err = windows.EnumServicesStatusEx(h, 0, windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL, &b[0], uint32(len(b)), &need, &n, &resume, nil); err == nil {
			break
		}
		b = make([]byte, len(b)+int(need))
	}
	if err != nil || n == 0 {
		return
	}
	for _, s := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&b[0])), n) {
		key := windows.UTF16PtrToString(s.ServiceName)
		v := Svc{Key: key, Name: windows.UTF16PtrToString(s.DisplayName), Running: s.ServiceStatusProcess.CurrentState == windows.SERVICE_RUNNING}
		if pid := s.ServiceStatusProcess.ProcessId; pid != 0 {
			v.App = owner[pid]
		}
		v.Needs = dependsOn(h, key)
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Svc) int { return slices.Compare([]string{a.Key}, []string{b.Key}) })
	return out
}

// configWords is 8 KB, the most Windows gives for one service. A variable, so the buffer is not put on the stack.
var configWords = 1 << 10

// dependsOn asks which services one needs. A service that may not be asked about gives none.
func dependsOn(manager windows.Handle, key string) (out []string) {
	name, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return
	}
	s, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return
	}
	defer windows.CloseServiceHandle(s)
	// Windows writes pointers into this, so it has to be aligned for them, and it is kept off the stack
	b := make([]uint64, configWords)
	need := new(uint32)
	cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&b[0]))
	if windows.QueryServiceConfig(s, cfg, uint32(8*len(b)), need) != nil || cfg.Dependencies == nil {
		return
	}
	for p := unsafe.Pointer(cfg.Dependencies); *(*uint16)(p) != 0; {
		d := windows.UTF16PtrToString((*uint16)(p))
		if d[0] != '+' { // a load group, not a service
			out = append(out, d)
		}
		p = unsafe.Add(p, 2*(len(windows.StringToUTF16(d))))
	}
	return out
}

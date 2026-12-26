//go:build windows

package pcmap

import (
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func itoa(i int) string { return strconv.Itoa(i) }

type Core struct {
	Load float64 `json:"load"`
	Eff  bool    `json:"eff"` // efficiency core
}
type Machine struct {
	Name    string   `json:"name"`
	CPU     string   `json:"cpu"`
	Board   string   `json:"board"`
	BIOS    string   `json:"bios"`
	Windows string   `json:"windows"`
	Boot    int64    `json:"boot"`
	Sticks  []Stick  `json:"sticks"`
	GPUs    []string `json:"gpus"`
}
type Stick struct {
	Slot  string `json:"slot"`
	Maker string `json:"maker"`
	Part  string `json:"part"`
	GB    int    `json:"gb"`
	Speed int    `json:"speed"`
}
type Mem struct {
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
}
type GPU struct {
	Name   string  `json:"name"`
	Load   float64 `json:"load"`
	Temp   float64 `json:"temp"`
	Watts  float64 `json:"watts"`
	Limit  float64 `json:"limit"`
	Max    float64 `json:"max"`
	Clock  float64 `json:"clock"`
	MClock float64 `json:"mclock"`
	Fan    float64 `json:"fan"`
	Used   uint64  `json:"used"`
	Total  uint64  `json:"total"`
}
type Net struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Desc  string   `json:"desc"`
	Up    bool     `json:"up"`
	Speed uint64   `json:"speed"`
	Addrs []string `json:"addrs"`
	In    float64  `json:"in"`
	Out   float64  `json:"out"`
	index uint32
}
type Disk struct {
	N       int     `json:"n"`
	Name    string  `json:"name"`
	Bus     string  `json:"bus"`
	Size    uint64  `json:"size"`
	Letters string  `json:"letters"`
	Read    float64 `json:"read"`
	Write   float64 `json:"write"`
}
type Sensor struct {
	Group string  `json:"group"`
	Name  string  `json:"name"`
	Kind  string  `json:"kind"`
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
}

/* ---------- processor ---------- */

type coreCollector struct {
	eff        []bool
	idle, busy []int64
}

func newCores() *coreCollector {
	c := &coreCollector{}
	var n uint32
	p := kernel32.NewProc("GetLogicalProcessorInformationEx")
	call(p, 0, 0, ptr(&n))
	if n == 0 {
		return c
	}
	b := make([]byte, n)
	if r, _ := call(p, 0, ptr(&b[0]), ptr(&n)); r == 0 {
		return c
	}
	type rec struct {
		mask  uint64
		class byte
	}
	var recs []rec
	top := byte(0)
	for o := 0; o+48 <= int(n); {
		r := rec{at[uint64](b, o+32), b[o+9]}
		recs = append(recs, r)
		top = max(top, r.class)
		size := int(at[uint32](b, o+4))
		if size == 0 {
			break
		}
		o += size
	}
	c.eff = make([]bool, 64)
	for _, r := range recs {
		for i := 0; i < 64; i++ {
			if r.mask>>i&1 == 1 {
				c.eff[i] = r.class < top
			}
		}
	}
	return c
}

func (c *coreCollector) read() (total float64, out []Core) {
	b := make([]byte, 48*256)
	var n uint32
	if windows.NtQuerySystemInformation(8, unsafe.Pointer(&b[0]), uint32(len(b)), &n) != nil {
		return
	}
	k := int(n) / 48
	idle, busy := make([]int64, k), make([]int64, k)
	var ti, tb int64
	for i := 0; i < k; i++ {
		idle[i] = at[int64](b, i*48)
		busy[i] = at[int64](b, i*48+8) + at[int64](b, i*48+16) - idle[i]
		core := Core{Eff: i < len(c.eff) && c.eff[i]}
		if len(c.idle) == k {
			di, db := idle[i]-c.idle[i], busy[i]-c.busy[i]
			ti += di
			tb += db
			if di+db > 0 {
				core.Load = 100 * float64(db) / float64(di+db)
			}
		}
		out = append(out, core)
	}
	c.idle, c.busy = idle, busy
	if ti+tb > 0 {
		total = 100 * float64(tb) / float64(ti+tb)
	}
	return
}

func memory() Mem {
	b := make([]byte, 64)
	*(*uint32)(unsafe.Pointer(&b[0])) = 64
	call(kernel32.NewProc("GlobalMemoryStatusEx"), ptr(&b[0]))
	t, a := at[uint64](b, 8), at[uint64](b, 16)
	return Mem{t, t - a}
}

func regStr(k registry.Key, path, name string) string {
	h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer h.Close()
	s, _, _ := h.GetStringValue(name)
	return strings.TrimSpace(s)
}
func regInt(k registry.Key, path, name string) (uint64, bool) {
	h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer h.Close()
	v, _, err := h.GetIntegerValue(name)
	return v, err == nil
}

func sticks() (out []Stick) {
	p := kernel32.NewProc("GetSystemFirmwareTable")
	n, ok := call(p, 0x52534D42, 0, 0, 0)
	if !ok || n < 8 {
		return
	}
	b := make([]byte, n)
	call(p, 0x52534D42, 0, ptr(&b[0]), n)
	b = b[8:]
	for len(b) >= 4 {
		typ, l := b[0], int(b[1])
		if l < 4 || l > len(b) {
			return
		}
		h := b[:l]
		e := l
		var ss []string
		for e+1 < len(b) && !(b[e] == 0 && b[e+1] == 0) {
			s := ansi(b[e:])
			ss = append(ss, strings.TrimSpace(s))
			e += len([]rune(s))
			if e+1 < len(b) && b[e+1] != 0 {
				e++
			}
		}
		str := func(o int) string {
			if o < len(h) && h[o] > 0 && int(h[o]) <= len(ss) {
				return ss[h[o]-1]
			}
			return ""
		}
		if typ == 17 {
			mb := int(at[uint16](h, 0x0C))
			if mb == 0x7FFF {
				mb = int(at[uint32](h, 0x1C))
			}
			if mb > 0 {
				sp := int(at[uint16](h, 0x20))
				if sp == 0 {
					sp = int(at[uint16](h, 0x15))
				}
				out = append(out, Stick{str(0x10), str(0x17), str(0x1A), mb / 1024, sp})
			}
		}
		if e+2 > len(b) {
			return
		}
		b = b[e+2:]
	}
	return
}

func machine() Machine {
	const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	const bios = `HARDWARE\DESCRIPTION\System\BIOS`
	m := Machine{
		CPU:   regStr(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"),
		Board: regStr(registry.LOCAL_MACHINE, bios, "BaseBoardProduct"),
		BIOS:  regStr(registry.LOCAL_MACHINE, bios, "BIOSVersion"),
	}
	m.Name, _ = windows.ComputerName()
	v := windows.RtlGetVersion()
	name := "Windows 10"
	if v.BuildNumber >= 22000 {
		name = "Windows 11"
	}
	ubr, _ := regInt(registry.LOCAL_MACHINE, cv, "UBR")
	m.Windows = strings.TrimSpace(name+" "+regStr(registry.LOCAL_MACHINE, cv, "DisplayVersion")) + ", build " + itoa(int(v.BuildNumber)) + "." + itoa(int(ubr))
	m.Boot = time.Now().Add(-windows.DurationSinceBoot()).UnixMilli()
	m.Sticks = sticks()
	return m
}

/* ---------- graphics ---------- */

type nvml struct {
	dev uintptr
	ok  bool
}

func nv(name string, a ...uintptr) bool {
	r, ok := call(nvmlDLL.NewProc(name), a...)
	return ok && r == 0
}
func newNVML() *nvml {
	g := &nvml{}
	g.ok = nvmlDLL.Load() == nil && nv("nvmlInit_v2") && nv("nvmlDeviceGetHandleByIndex_v2", 0, ptr(&g.dev))
	return g
}
func (g *nvml) read() *GPU {
	if !g.ok {
		return nil
	}
	num := func(fn string, a ...uintptr) float64 {
		var v uint32
		if !nv(fn, append(append([]uintptr{g.dev}, a...), ptr(&v))...) {
			return -1
		}
		return float64(v)
	}
	mw := func(v float64) float64 {
		if v < 0 {
			return v
		}
		return v / 1000
	}
	o := &GPU{}
	nm := make([]byte, 96)
	if nv("nvmlDeviceGetName", g.dev, ptr(&nm[0]), 96) {
		o.Name = ansi(nm)
	}
	var u [2]uint32
	nv("nvmlDeviceGetUtilizationRates", g.dev, ptr(&u[0]))
	o.Load = float64(u[0])
	var m [3]uint64
	nv("nvmlDeviceGetMemoryInfo", g.dev, ptr(&m[0]))
	o.Total, o.Used = m[0], m[2]
	o.Temp = num("nvmlDeviceGetTemperature", 0)
	o.Watts = mw(num("nvmlDeviceGetPowerUsage"))
	o.Limit = mw(num("nvmlDeviceGetEnforcedPowerLimit"))
	var lo, hi uint32
	if nv("nvmlDeviceGetPowerManagementLimitConstraints", g.dev, ptr(&lo), ptr(&hi)) {
		o.Max = float64(hi) / 1000
	}
	o.Clock = num("nvmlDeviceGetClockInfo", 0)
	o.MClock = num("nvmlDeviceGetClockInfo", 2)
	o.Fan = num("nvmlDeviceGetFanSpeed")
	return o
}

/* ---------- performance counters ---------- */

type pdh struct {
	q                                 uintptr
	engine, gmem, rd, wr, perf, dread uintptr
}

func newPDH() *pdh {
	p := &pdh{}
	if r, ok := call(pdhDLL.NewProc("PdhOpenQueryW"), 0, 0, ptr(&p.q)); !ok || r != 0 {
		return nil
	}
	add := func(path string) (h uintptr) {
		if r, _ := call(pdhDLL.NewProc("PdhAddEnglishCounterW"), p.q, ptr(u16(path)), 0, ptr(&h)); r != 0 {
			return 0
		}
		return h
	}
	p.engine = add(`\GPU Engine(*)\Utilization Percentage`)
	p.gmem = add(`\GPU Process Memory(*)\Dedicated Usage`)
	p.rd = add(`\PhysicalDisk(*)\Disk Read Bytes/sec`)
	p.wr = add(`\PhysicalDisk(*)\Disk Write Bytes/sec`)
	p.perf = add(`\Processor Information(_Total)\% Processor Performance`)
	return p
}
func (p *pdh) collect() {
	if p != nil {
		call(pdhDLL.NewProc("PdhCollectQueryData"), p.q)
	}
}
func (p *pdh) array(c uintptr, f func(inst string, v float64)) {
	if p == nil || c == 0 {
		return
	}
	var size, n uint32
	fn := pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
	r, ok := call(fn, c, 0x8200, ptr(&size), ptr(&n), 0)
	if !ok || r != 0x800007D2 || size == 0 {
		return
	}
	size += 8192
	b := make([]uint64, size/8+1)
	if r, _ = call(fn, c, 0x8200, ptr(&size), ptr(&n), ptr(&b[0])); r != 0 {
		return
	}
	for i := 0; i < int(n) && i*3+2 < len(b); i++ {
		if st := uint32(b[i*3+1]); st > 1 {
			continue
		}
		name := windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&b[i*3])))
		f(name, *(*float64)(unsafe.Pointer(&b[i*3+2])))
	}
}

func instPid(s string) uint32 {
	s = strings.TrimPrefix(s, "pid_")
	i := strings.IndexByte(s, '_')
	if i < 0 {
		return 0
	}
	v, _ := strconv.ParseUint(s[:i], 10, 32)
	return uint32(v)
}

// gpuByPid follows Task Manager: a process's figure is its busiest engine, not the sum.
func (p *pdh) gpuByPid() (map[uint32]float64, map[uint32]uint64) {
	use, mem := map[uint32]float64{}, map[uint32]uint64{}
	eng := map[string]float64{}
	if p == nil {
		return use, mem
	}
	p.array(p.engine, func(s string, v float64) {
		if v <= 0 {
			return
		}
		pid := instPid(s)
		k := itoa(int(pid)) + s[max(0, strings.Index(s, "luid")):]
		eng[k] += v
		use[pid] = math.Max(use[pid], eng[k])
	})
	p.array(p.gmem, func(s string, v float64) { mem[instPid(s)] += uint64(math.Max(v, 0)) })
	return use, mem
}
func (p *pdh) disks(ds []Disk) {
	if p == nil {
		return
	}
	set := func(f func(*Disk, float64)) func(string, float64) {
		return func(s string, v float64) {
			num, rest, _ := strings.Cut(s, " ")
			n, err := strconv.Atoi(num)
			if err != nil {
				return
			}
			for i := range ds {
				if ds[i].N == n {
					ds[i].Letters = rest
					f(&ds[i], v)
				}
			}
		}
	}
	p.array(p.rd, set(func(d *Disk, v float64) { d.Read = v }))
	p.array(p.wr, set(func(d *Disk, v float64) { d.Write = v }))
}

/* ---------- disks ---------- */

var busNames = map[uint32]string{1: "SCSI", 3: "ATA", 7: "USB", 8: "RAID", 11: "SATA", 14: "Virtual", 15: "Virtual", 16: "Storage Spaces", 17: "NVMe"}

func openDev(path string) (windows.Handle, error) {
	return windows.CreateFile(u16(path), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

func physicalDisks() (out []Disk) {
	for i := 0; i < 16; i++ {
		h, err := openDev(`\\.\PhysicalDrive` + itoa(i))
		if err != nil {
			continue
		}
		d := Disk{N: i}
		q, b := make([]byte, 12), make([]byte, 1024)
		var n uint32
		if windows.DeviceIoControl(h, 0x2D1400, &q[0], 12, &b[0], 1024, &n, nil) == nil {
			for _, o := range []int{12, 16} {
				if s := int(at[uint32](b, o)); s > 0 && s < len(b) {
					d.Name = strings.TrimSpace(d.Name + " " + strings.TrimSpace(ansi(b[s:])))
				}
			}
			d.Bus = busNames[at[uint32](b, 28)]
		}
		if windows.DeviceIoControl(h, 0x700A0, nil, 0, &b[0], 1024, &n, nil) == nil {
			d.Size = at[uint64](b, 24)
		}
		windows.CloseHandle(h)
		out = append(out, d)
	}
	return
}

/* ---------- network ---------- */

type netCollector struct {
	prev map[uint32][2]uint64
	last time.Time
}

func (c *netCollector) read() (out []Net) {
	size := uint32(32 << 10)
	var b []byte
	for i := 0; ; i++ {
		b = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0xE, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])), &size)
		if err == nil {
			break
		}
		if i > 3 {
			return
		}
	}
	now := time.Now()
	dt := now.Sub(c.last).Seconds()
	prev := map[uint32][2]uint64{}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])); a != nil; a = a.Next {
		if a.IfType == 24 || a.IfIndex == 0 {
			continue
		}
		n := Net{Name: windows.UTF16PtrToString(a.FriendlyName), Desc: windows.UTF16PtrToString(a.Description),
			Up: a.OperStatus == 1, index: a.IfIndex, ID: itoa(int(a.IfIndex)), Addrs: []string{}}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if ip := u.Address.IP(); ip != nil {
				if v4 := ip.To4(); v4 != nil {
					ip = v4
				}
				n.Addrs = append(n.Addrs, net.IP(ip).String())
			}
		}
		if !n.Up && (strings.Contains(n.Desc, "Wi-Fi Direct") || strings.Contains(n.Desc, "Personal Area")) {
			continue
		}
		row := windows.MibIfRow2{InterfaceIndex: a.IfIndex}
		if windows.GetIfEntry2Ex(0, &row) == nil {
			n.Speed = row.ReceiveLinkSpeed
			if n.Speed > 1<<60 {
				n.Speed = 0
			}
			if o, ok := c.prev[a.IfIndex]; ok && dt > 0 && row.InOctets >= o[0] && row.OutOctets >= o[1] {
				n.In, n.Out = float64(row.InOctets-o[0])/dt, float64(row.OutOctets-o[1])/dt
			}
			prev[a.IfIndex] = [2]uint64{row.InOctets, row.OutOctets}
		}
		out = append(out, n)
	}
	c.prev, c.last = prev, now
	return
}

/* ---------- HWiNFO, if it is running with shared memory on ---------- */

func hwinfo() []Sensor {
	h, ok := call(kernel32.NewProc("OpenFileMappingW"), 4, 0, ptr(u16(`Global\HWiNFO_SENS_SM2`)))
	if !ok || h == 0 {
		return nil
	}
	defer windows.CloseHandle(windows.Handle(h))
	p, err := windows.MapViewOfFile(windows.Handle(h), 4, 0, 0, 0)
	if err != nil {
		return nil
	}
	defer windows.UnmapViewOfFile(p)
	var mbi windows.MemoryBasicInformation
	if windows.VirtualQuery(p, &mbi, unsafe.Sizeof(mbi)) != nil || mbi.RegionSize < 44 {
		return nil
	}
	b := unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), int(mbi.RegionSize))
	so, ss, sn := int(at[uint32](b, 20)), int(at[uint32](b, 24)), int(at[uint32](b, 28))
	ro, rs, rn := int(at[uint32](b, 32)), int(at[uint32](b, 36)), int(at[uint32](b, 40))
	if sn > 500 || rn > 5000 || rs < 316 || ss < 264 || so+ss*sn > len(b) || ro+rs*rn > len(b) {
		return nil
	}
	kinds := []string{"", "temp", "volt", "fan", "current", "power", "clock", "usage", "other"}
	var out []Sensor
	for i := 0; i < rn; i++ {
		r := b[ro+i*rs : ro+(i+1)*rs]
		t, si := int(at[uint32](r, 0)), int(at[uint32](r, 4))
		if t != 1 && t != 3 && t != 5 || si >= sn {
			continue
		}
		s := b[so+si*ss : so+(si+1)*ss]
		g := ansi(s[136:264])
		if g == "" {
			g = ansi(s[8:136])
		}
		v := at[float64](r, 284)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, Sensor{g, ansi(r[12:140]), kinds[t], ansi(r[268:284]), math.Round(v*10) / 10})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

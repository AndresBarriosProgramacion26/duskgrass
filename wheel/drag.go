package wheel

import (
	"math"
	"time"
)

// The middle of the wheel and its edge, on a wheel drawn Width wide.
const (
	Width  = 440
	middle = 76
	edge   = 220
)

// Dwell is how long files must rest on a group before it opens, or on the middle before the ring before comes back.
const Dwell = 450 * time.Millisecond

// Wedge says which place a point is over, -1 the middle and -2 outside. x and y are from the top left of the drawing.
func Wedge(x, y float64) int {
	x, y = x-Width/2, y-Width/2
	switch r := math.Hypot(x, y); {
	case r < middle:
		return -1
	case r > edge:
		return -2
	}
	return (int(math.Round(math.Atan2(x, -y)/(2*math.Pi/Slots))) + Slots) % Slots
}

// Drag follows files held over the wheel. Windows gives no clicks meanwhile, so resting opens a group.
type Drag struct {
	Wheel *Wheel
	Path  []int // the groups opened, from the first ring
	At    int   // the place under the pointer, -1 middle, -2 outside
	since time.Time
}

// NewDrag starts over a wheel with nothing under the pointer.
func NewDrag(w *Wheel) *Drag { return &Drag{Wheel: w, At: -2} }

func (d *Drag) ring() []*Slice {
	l := d.Wheel.Ring
	for _, i := range d.Path {
		l = l[i].Ring
	}
	return l
}

func (d *Drag) under() *Slice {
	if d.At < 0 {
		return nil
	}
	return d.ring()[d.At]
}

// Over is told where the pointer is; it is called again and again while it rests. It says whether the drawing changed.
func (d *Drag) Over(x, y float64, now time.Time) (changed bool) {
	at := Wedge(x, y)
	if at != d.At {
		d.At, d.since = at, now
		return true
	}
	if now.Sub(d.since) < Dwell {
		return false
	}
	if s := d.under(); s != nil && s.Ring != nil {
		d.Path = append(d.Path, d.At)
		d.since = now
		return true
	}
	if at == -1 && len(d.Path) > 0 {
		d.Path = d.Path[:len(d.Path)-1]
		d.since = now
		return true
	}
	return false
}

// Choice is what letting go here would do; false over a group, an empty place, the middle or outside.
func (d *Drag) Choice() (Run, bool) {
	s := d.under()
	if s == nil || s.Off || s.Ring != nil {
		return Run{}, false
	}
	return d.Wheel.Run(s.ID)
}

package convert

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

/* 3D models: STL, OBJ and 3MF, which hold the same thing for printing, a surface of triangles. They are turned into
   one another and drawn as a still picture. Colours, materials and printer settings are not carried over. */

const mostTriangles = 3_000_000

type vec struct{ x, y, z float32 }
type triangle [3]vec

var errModel = errors.New("it is damaged, or not a model that can be read here")
var errTooFine = errors.New("that model has too many triangles to handle here")

// readModel gives the surface of an STL, OBJ or 3MF file.
func readModel(file string) (t []triangle, err error) {
	defer func() {
		if recover() != nil {
			t, err = nil, errModel
		}
	}()
	if i, e := os.Stat(file); e != nil || i.Size() > mostFile {
		return nil, errTooFine
	}
	switch ending(file) {
	case ".stl":
		t, err = readSTL(file)
	case ".obj":
		t, err = readOBJ(file)
	case ".3mf":
		t, err = read3MF(file)
	default:
		err = errModel
	}
	if err == nil && len(t) == 0 {
		err = errModel
	}
	if err != nil {
		if !errors.Is(err, errTooFine) {
			err = errModel
		}
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return t, nil
}

func number32(s string) (float32, error) {
	v, err := strconv.ParseFloat(s, 32)
	if err == nil && (math.IsNaN(v) || math.IsInf(v, 0)) {
		err = errModel
	}
	return float32(v), err
}

func point(f []string) (vec, error) {
	if len(f) < 3 {
		return vec{}, errModel
	}
	x, e1 := number32(f[0])
	y, e2 := number32(f[1])
	z, e3 := number32(f[2])
	return vec{x, y, z}, errors.Join(e1, e2, e3)
}

func readSTL(file string) ([]triangle, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var out []triangle
	// a binary one says how many triangles it has, and is exactly that long
	if len(b) >= 84 {
		if n := int(binary.LittleEndian.Uint32(b[80:])); n > 0 && len(b) == 84+50*n {
			if n > mostTriangles {
				return nil, errTooFine
			}
			at := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[o:])) }
			for i := range n {
				var t triangle
				for k := range t {
					o := 84 + 50*i + 12 + 12*k
					t[k] = vec{at(o), at(o + 4), at(o + 8)}
					for _, v := range []float32{t[k].x, t[k].y, t[k].z} {
						if v != v || v > math.MaxFloat32 || v < -math.MaxFloat32 {
							return nil, errModel
						}
					}
				}
				out = append(out, t)
			}
			return out, nil
		}
	}
	var corners []vec
	s := bufio.NewScanner(bytes.NewReader(b))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) == 4 && strings.EqualFold(f[0], "vertex") {
			p, err := point(f[1:])
			if err != nil {
				return nil, err
			}
			if corners = append(corners, p); len(corners) == 3 {
				out, corners = append(out, triangle(corners)), corners[:0]
				if len(out) > mostTriangles {
					return nil, errTooFine
				}
			}
		}
	}
	return out, s.Err()
}

func readOBJ(file string) ([]triangle, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var points []vec
	var out []triangle
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		w := strings.Fields(s.Text())
		if len(w) == 0 {
			continue
		}
		switch w[0] {
		case "v":
			p, err := point(w[1:])
			if err != nil {
				return nil, err
			}
			if points = append(points, p); len(points) > mostTriangles*2 {
				return nil, errTooFine
			}
		case "f":
			var face []vec
			for _, c := range w[1:] {
				a, _, _ := strings.Cut(c, "/")
				n, err := strconv.Atoi(a)
				if n < 0 { // counted back from the last
					n += len(points) + 1
				}
				if err != nil || n < 1 || n > len(points) {
					return nil, errModel
				}
				face = append(face, points[n-1])
			}
			for i := 2; i < len(face); i++ { // a face of many corners, as a fan
				out = append(out, triangle{face[0], face[i-1], face[i]})
			}
			if len(out) > mostTriangles {
				return nil, errTooFine
			}
		}
	}
	return out, s.Err()
}

type matrix [12]float32 // as 3MF writes it: three columns of turning and stretching, then the move

var still = matrix{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}

func (m matrix) on(p vec) vec {
	return vec{p.x*m[0] + p.y*m[3] + p.z*m[6] + m[9], p.x*m[1] + p.y*m[4] + p.z*m[7] + m[10], p.x*m[2] + p.y*m[5] + p.z*m[8] + m[11]}
}

func transform(s string) matrix {
	f := strings.Fields(s)
	if len(f) != 12 {
		return still
	}
	var m matrix
	for i := range m {
		v, err := number32(f[i])
		if err != nil {
			return still
		}
		m[i] = v
	}
	return m
}

type use struct {
	file, id string
	m        matrix
}
type object struct {
	tri   []triangle
	parts []use
}

func read3MF(file string) ([]triangle, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	objects := map[string]*object{} // by the file they are in, then their number
	var build []use
	seen := map[string]bool{}
	read := int64(0)
	var load func(name string, root bool) error
	load = func(name string, root bool) error {
		name = strings.TrimPrefix(path.Clean("/"+name), "/")
		if seen[name] || len(seen) > 500 {
			return nil
		}
		seen[name] = true
		i := slices.IndexFunc(z.File, func(f *zip.File) bool { return strings.EqualFold(f.Name, name) })
		if i < 0 {
			return errModel
		}
		r, err := z.File[i].Open()
		if err != nil {
			return err
		}
		defer r.Close()
		counted := &io.LimitedReader{R: r, N: mostFile - read}
		d := xml.NewDecoder(counted)
		var o *object
		var points []vec
		var more []string
		total := 0
		attr := func(e xml.StartElement, n string) string {
			for _, a := range e.Attr {
				if a.Name.Local == n {
					return a.Value
				}
			}
			return ""
		}
		for {
			t, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			e, ok := t.(xml.StartElement)
			if !ok {
				continue
			}
			switch e.Name.Local {
			case "object":
				o, points = &object{}, nil
				objects[name+"#"+attr(e, "id")] = o
			case "vertex":
				p, err := point([]string{attr(e, "x"), attr(e, "y"), attr(e, "z")})
				if err != nil {
					return err
				}
				if points = append(points, p); len(points) > mostTriangles*2 {
					return errTooFine
				}
			case "triangle":
				var t triangle
				for k, n := range []string{"v1", "v2", "v3"} {
					i, err := strconv.Atoi(attr(e, n))
					if err != nil || i < 0 || i >= len(points) || o == nil {
						return errModel
					}
					t[k] = points[i]
				}
				if total++; total > mostTriangles {
					return errTooFine
				}
				o.tri = append(o.tri, t)
			case "component", "item":
				u := use{file: name, id: attr(e, "objectid"), m: transform(attr(e, "transform"))}
				if p := attr(e, "path"); p != "" { // some slicers keep each object in a file of its own
					u.file = strings.TrimPrefix(path.Clean("/"+p), "/")
					more = append(more, u.file)
				}
				if e.Name.Local == "item" {
					if root {
						build = append(build, u)
					}
				} else if o != nil {
					o.parts = append(o.parts, u)
				}
			}
		}
		read = mostFile - counted.N
		for _, p := range more {
			if err := load(p, false); err != nil {
				return err
			}
		}
		return nil
	}
	if err := load("3D/3dmodel.model", true); err != nil {
		return nil, err
	}
	var out []triangle
	steps := 0
	var place func(u use, outer []matrix, deep int) error
	place = func(u use, outer []matrix, deep int) error {
		o := objects[u.file+"#"+u.id]
		if steps++; o == nil || deep > 16 || steps > 100_000 {
			return errModel
		}
		chain := append([]matrix{u.m}, outer...)
		if len(out)+len(o.tri) > mostTriangles {
			return errTooFine
		}
		for _, t := range o.tri {
			for _, m := range chain {
				t = triangle{m.on(t[0]), m.on(t[1]), m.on(t[2])}
			}
			out = append(out, t)
		}
		for _, c := range o.parts {
			if err := place(c, chain, deep+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, u := range build {
		if err := place(u, nil, 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// writeModel writes the surface as to says: stl (binary), obj or 3mf.
func writeModel(w io.Writer, t []triangle, to string) error {
	switch to {
	case "stl":
		b := bufio.NewWriter(w)
		b.Write(make([]byte, 80))
		binary.Write(b, binary.LittleEndian, uint32(len(t)))
		for _, x := range t {
			n := normal(x)
			binary.Write(b, binary.LittleEndian, [4]vec{n, x[0], x[1], x[2]})
			b.Write([]byte{0, 0})
		}
		return b.Flush()
	case "obj":
		points, faces := shared(t)
		b := bufio.NewWriter(w)
		for _, p := range points {
			fmt.Fprintf(b, "v %g %g %g\n", p.x, p.y, p.z)
		}
		for _, f := range faces {
			fmt.Fprintf(b, "f %d %d %d\n", f[0]+1, f[1]+1, f[2]+1)
		}
		return b.Flush()
	case "3mf":
		points, faces := shared(t)
		z := zip.NewWriter(w)
		add := func(name, text string) (io.Writer, error) {
			f, err := z.Create(name)
			if err == nil {
				_, err = io.WriteString(f, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+text)
			}
			return f, err
		}
		if _, err := add("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/></Types>`); err != nil {
			return err
		}
		if _, err := add("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>`); err != nil {
			return err
		}
		f, err := add("3D/3dmodel.model", `<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources><object id="1" type="model"><mesh><vertices>`)
		if err != nil {
			return err
		}
		b := bufio.NewWriter(f)
		for _, p := range points {
			fmt.Fprintf(b, `<vertex x="%g" y="%g" z="%g"/>`, p.x, p.y, p.z)
		}
		b.WriteString(`</vertices><triangles>`)
		for _, x := range faces {
			fmt.Fprintf(b, `<triangle v1="%d" v2="%d" v3="%d"/>`, x[0], x[1], x[2])
		}
		b.WriteString(`</triangles></mesh></object></resources><build><item objectid="1"/></build></model>`)
		if err := b.Flush(); err != nil {
			return err
		}
		return z.Close()
	}
	return errModel
}

// shared names each corner once.
func shared(t []triangle) (points []vec, faces [][3]int) {
	at := map[vec]int{}
	for _, x := range t {
		var f [3]int
		for k, p := range x {
			n, ok := at[p]
			if !ok {
				n = len(points)
				at[p], points = n, append(points, p)
			}
			f[k] = n
		}
		faces = append(faces, f)
	}
	return
}

func normal(t triangle) vec {
	ax, ay, az := t[1].x-t[0].x, t[1].y-t[0].y, t[1].z-t[0].z
	bx, by, bz := t[2].x-t[0].x, t[2].y-t[0].y, t[2].z-t[0].z
	n := vec{ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx}
	if l := float32(math.Sqrt(float64(n.x*n.x + n.y*n.y + n.z*n.z))); l > 0 {
		n.x, n.y, n.z = n.x/l, n.y/l, n.z/l
	}
	return n
}

// renderModel draws the model seen from the front, a little from the side and above, on nothing. size is how large the
// model is along x, y and z, in its own units.
func renderModel(file string, w, h int) (img *image.NRGBA, size [3]float32, err error) {
	t, err := readModel(file)
	if err != nil {
		return nil, size, err
	}
	low, high := t[0][0], t[0][0]
	for _, x := range t {
		for _, p := range x {
			low = vec{min(low.x, p.x), min(low.y, p.y), min(low.z, p.z)}
			high = vec{max(high.x, p.x), max(high.y, p.y), max(high.z, p.z)}
		}
	}
	size = [3]float32{high.x - low.x, high.y - low.y, high.z - low.z}
	mid := vec{(low.x + high.x) / 2, (low.y + high.y) / 2, (low.z + high.z) / 2}
	const turn, tilt = -0.6, 0.5
	st, ct := float32(math.Sin(turn)), float32(math.Cos(turn))
	sv, cv := float32(math.Sin(tilt)), float32(math.Cos(tilt))
	// printed things stand on z, so z is up: right, up and towards the eye
	view := func(p vec) vec {
		x, y, z := p.x-mid.x, p.y-mid.y, p.z-mid.z
		x, y = x*ct-y*st, x*st+y*ct
		return vec{x, z*cv + y*sv, z*sv - y*cv}
	}
	var far float32
	for _, x := range t {
		for _, p := range x {
			q := view(p)
			far = max(far, abs(q.x)/float32(w), abs(q.y)/float32(h))
		}
	}
	if !(far > 0) || math.IsInf(float64(far), 0) {
		return nil, size, errModel
	}
	// drawn twice as large and halved, for smooth edges
	W, H := w*2, h*2
	k := 0.92 / far
	big := image.NewNRGBA(image.Rect(0, 0, W, H))
	depth := make([]float32, W*H)
	for i := range depth {
		depth[i] = float32(math.Inf(-1))
	}
	drawn := 0
	for _, x := range t {
		var p [3]vec
		for i, c := range x {
			q := view(c)
			p[i] = vec{float32(W)/2 + q.x*k, float32(H)/2 - q.y*k, q.z}
		}
		n := normal(triangle{view(x[0]), view(x[1]), view(x[2])})
		light := 0.25 + 0.75*abs(n.x*-0.35+n.y*0.55+n.z*0.76)
		c := color.NRGBA{uint8(225 * min(light, 1)), uint8(92 * min(light, 1)), uint8(84 * min(light, 1)), 255}
		x0, x1 := max(int(min(p[0].x, p[1].x, p[2].x)), 0), min(int(max(p[0].x, p[1].x, p[2].x))+1, W-1)
		y0, y1 := max(int(min(p[0].y, p[1].y, p[2].y)), 0), min(int(max(p[0].y, p[1].y, p[2].y))+1, H-1)
		area := (p[1].x-p[0].x)*(p[2].y-p[0].y) - (p[2].x-p[0].x)*(p[1].y-p[0].y)
		if area == 0 || x1 < x0 || y1 < y0 {
			continue
		}
		if drawn += (x1 - x0 + 1) * (y1 - y0 + 1); drawn > 400_000_000 { // a made-up file of huge overlapping faces
			return nil, size, errTooFine
		}
		for y := y0; y <= y1; y++ {
			for X := x0; X <= x1; X++ {
				px, py := float32(X)+0.5, float32(y)+0.5
				a := ((p[1].x-px)*(p[2].y-py) - (p[2].x-px)*(p[1].y-py)) / area
				b := ((p[2].x-px)*(p[0].y-py) - (p[0].x-px)*(p[2].y-py)) / area
				if a < 0 || b < 0 || a+b > 1 {
					continue
				}
				z := a*p[0].z + b*p[1].z + (1-a-b)*p[2].z
				if i := y*W + X; z > depth[i] {
					depth[i] = z
					big.SetNRGBA(X, y, c)
				}
			}
		}
	}
	return scaled(big, w, h).(*image.NRGBA), size, nil
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

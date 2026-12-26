// Package journal adds lines to a file that keeps one record a line.
package journal

import "os"

// Append writes one line at the end of f, which is open for reading and appending. A power cut in the middle of a write
// leaves half a line; the next record starts on a line of its own, or it would be lost along with that half.
func Append(f *os.File, line []byte) error {
	out := append(append([]byte{}, line...), '\n')
	i, err := f.Stat()
	if err != nil {
		return err
	}
	if i.Size() > 0 {
		last := []byte{0}
		if _, err := f.ReadAt(last, i.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			out = append([]byte{'\n'}, out...)
		}
	}
	_, err = f.Write(out)
	return err
}

package versions

import "path/filepath"

// What the Go back page reads (web/goback.js). The Windows and the Linux Duskgrass both answer with these.

type VersionShown struct {
	ID   string `json:"id"`
	When string `json:"when"`
	Size string `json:"size"`
}

type FileShown struct {
	Name     string         `json:"name"`
	Folder   string         `json:"folder"`
	Gone     bool           `json:"gone,omitempty"`
	Versions []VersionShown `json:"versions"`
}

type HistoryShown struct {
	On      bool        `json:"on"`
	Note    string      `json:"note,omitempty"`    // what could not be kept
	Stopped string      `json:"stopped,omitempty"` // when the PC last stopped without shutting down
	Last    []FileShown `json:"last,omitempty"`    // the files saved in the hours before that
	Files   []FileShown `json:"files"`
	Checks  []string    `json:"checks,omitempty"` // how often the person stepped in, by month
}

// Show is a file with its newest versions, sizes in the words size gives.
func Show(f File, l []Version, size func(int64) string) FileShown {
	out := FileShown{Name: filepath.Base(f.Path), Folder: filepath.Dir(f.Path), Gone: f.Gone, Versions: []VersionShown{}}
	for _, v := range l[:min(len(l), 200)] {
		out.Versions = append(out.Versions, VersionShown{v.ID, v.At.Local().Format("2 Jan, 15:04:05"), size(v.Size)})
	}
	return out
}

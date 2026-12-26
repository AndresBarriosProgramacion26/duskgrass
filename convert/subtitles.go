package convert

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

/* Subtitles, SRT and WebVTT, which say the same times in slightly different words. */

var (
	srtTime = regexp.MustCompile(`^(\d{1,2}:\d\d:\d\d),(\d{3}) --> (\d{1,2}:\d\d:\d\d),(\d{3})(.*)$`)
	vttTime = regexp.MustCompile(`^(?:(\d+):)?(\d\d:\d\d)\.(\d{3}) --> (?:(\d+):)?(\d\d:\d\d)\.(\d{3})`)
)

func subtitles(file, to string) (string, error) {
	i, err := os.Stat(file)
	if err != nil || i.Size() > 16<<20 {
		return "", errors.New(filepath.Base(file) + " could not be read as subtitles")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", errors.New(filepath.Base(file) + " could not be read as subtitles")
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n"), "\n")
	var out []string
	times := 0
	if to == "vtt" {
		out = []string{"WEBVTT", ""}
		for _, l := range lines {
			if m := srtTime.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
				l, times = m[1]+"."+m[2]+" --> "+m[3]+"."+m[4], times+1
				if len(m[1]) == 7 {
					l = "0" + l
				}
			}
			out = append(out, l)
		}
	} else {
		full := func(h, rest, ms string) string {
			for len(h) < 2 {
				h = "0" + h
			}
			return h + ":" + rest + "," + ms
		}
		n, inside := 0, false
		for _, l := range lines {
			switch m := vttTime.FindStringSubmatch(strings.TrimSpace(l)); {
			case m != nil:
				n, times, inside = n+1, times+1, true
				out = append(out, strconv.Itoa(n), full(m[1], m[2], m[3])+" --> "+full(m[4], m[5], m[6]))
			case l == "":
				if inside {
					out, inside = append(out, ""), false
				}
			case inside:
				out = append(out, l)
			}
		}
	}
	if times == 0 {
		return "", errors.New(filepath.Base(file) + " has no subtitle times in it")
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n", nil
}

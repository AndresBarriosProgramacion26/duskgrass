// Package update asks whether a newer Duskgrass has been released. It sends the request and the program's name, and
// nothing about the PC or the person.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// A release's tag: v0.2.0, or 0.2.0, with or without a word after it such as -beta.
var tag = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})(-[0-9A-Za-z.]{1,20})?$`)

func parts(s string) (n [4]int, ok bool) {
	m := tag.FindStringSubmatch(s)
	if m == nil {
		return n, false
	}
	for i := range 3 {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	if m[4] == "" { // a finished release comes after its own betas
		n[3] = 1
	}
	return n, true
}

// Newer says whether latest comes after have. Anything that is not a version is not newer.
func Newer(have, latest string) bool {
	a, ok := parts(have)
	b, is := parts(latest)
	if !ok || !is {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

// Latest gives the newest version among the releases of repo ("owner/name"), betas included. api is GitHub's address.
func Latest(ctx context.Context, c *http.Client, api, repo string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(api, "/")+"/repos/"+repo+"/releases?per_page=10", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Duskgrass")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errors.New("GitHub answered " + res.Status)
	}
	var list []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&list); err != nil {
		return "", err
	}
	best := ""
	for _, r := range list {
		if _, ok := parts(r.Tag); ok && !r.Draft && (best == "" || Newer(best, r.Tag)) {
			best = r.Tag
		}
	}
	return best, nil
}

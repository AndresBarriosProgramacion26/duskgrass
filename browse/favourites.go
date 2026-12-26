package browse

import "slices"

const mostFavourites = 1000

// Favourites are the addresses the person keeps, in one file on this computer. No AI is given them.
type Favourites struct {
	file string
	list []Visit // in the order they were kept
}

func OpenFavourites(file string) *Favourites {
	f := &Favourites{file: file}
	load(file, &f.list)
	return f
}

func (f *Favourites) place(address string) int {
	return slices.IndexFunc(f.list, func(v Visit) bool { return v.URL == address })
}

func (f *Favourites) Has(address string) bool { return f.place(plain(address)) >= 0 }

func (f *Favourites) List() []Visit { return append([]Visit{}, f.list...) }

// Toggle keeps an address, or lets it go if it is kept.
func (f *Favourites) Toggle(address, title string) {
	if address = plain(address); address == "" {
		return
	}
	if f.place(address) >= 0 {
		f.Remove(address)
		return
	}
	if len(f.list) < mostFavourites {
		f.list = append(f.list, Visit{URL: address, Title: title})
		save(f.file, f.list)
	}
}

func (f *Favourites) Remove(address string) {
	if i := f.place(address); i >= 0 {
		f.list = slices.Delete(f.list, i, i+1)
		save(f.file, f.list)
	}
}

// Add keeps the addresses that are not kept yet, as far as there is room. It says how many went in.
func (f *Favourites) Add(l []Visit) (int, error) {
	n := 0
	for _, v := range l {
		if v.URL = plain(v.URL); v.URL == "" || f.place(v.URL) >= 0 || len(f.list) >= mostFavourites {
			continue
		}
		f.list = append(f.list, v)
		n++
	}
	if n == 0 {
		return 0, nil
	}
	return n, save(f.file, f.list)
}

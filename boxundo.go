//go:build windows

package main

// The way back from what the box changed. Before a step runs, how things are is looked at, and after it worked the way
// back is kept: it shows as a line with Undo, and under Go back. It lasts until Duskgrass is closed.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/correct"
)

// lookFirst looks before a step runs. What it gives is called after the step worked, and answers with what takes the
// step back, or nil when nothing changed.
type lookFirst func(h *hub, name string) (after func() (back func() error))

var waysBack map[string]lookFirst

// keepsNoUndo is every other step the box may run without a question, with why it keeps no Undo. A step that changes
// something that can't be put back must ask first instead.
var keepsNoUndo = map[string]string{
	"app":                "it only opens a program, which closes like any other",
	"game":               "it only starts a game, which closes like any other",
	"files":              "it only shows what was found",
	"put-away":           "it only shows a list; the move itself has its own Undo",
	"web":                "it only opens a search, and runs unasked only when a search was asked for",
	"sharing":            "it only opens a page",
	"phone":              "it only opens an app of the phone, which closes like any other",
	"make":               "the new files have their own Undo",
	"draw":               "the new picture has its own Undo",
	"session":            "\u201cBring my work back\u201d is its way back",
	"project-stop":       "starting the project again is its way back, and that asks first",
	"grab":               "nothing is taken until the person draws around a part themselves",
	"grab-words":         "it only copies words, and only once the person draws around them",
	"lock":               "nothing is changed",
	"sleep":              "nothing is changed",
	"net-forget-lookups": "Windows looks the addresses up again by itself",
	"ollama-free":        "the model loads again the next time it is used",
	"ollama-loaded":      "it only shows",
	"ollama-models":      "it only shows",
	"tailscale-status":   "it only shows",
	"music-now":          "it only shows",
	"vps-connect":        "it only brings back a drive that was not there",
	"music-play":         "Stop ends it, but what played before is not kept",
	"music-stop":         "what was playing, and where it was, is not kept",
}

// cantUndo are the steps that lose something for good. A card that asks about one says so.
var cantUndo = []string{"music-play", "music-stop"}

func init() {
	sounds := func(*hub, string) func() func() error {
		was := sound()
		return func() func() error {
			now := sound()
			if was == nil || now == nil || *was == *now {
				return nil
			}
			return func() error {
				if cur := sound(); cur != nil && *cur != *now {
					return errMoved
				}
				if err := setVolume(was.Level); err != nil {
					return err
				}
				return setMute(was.Mute)
			}
		}
	}
	waysBack = map[string]lookFirst{
		"volume": sounds, "mute": sounds, "unmute": sounds,
		"tune": tuneWayBack,
		"time-zone": func(*hub, string) func() func() error {
			was := zoneNow().ID
			return func() func() error {
				if was == "" || zoneNow().ID == was {
					return nil
				}
				now := zoneNow().ID
				return func() error {
					if zoneNow().ID != now {
						return errMoved
					}
					return setZone(was)
				}
			}
		},
		"mode": func(*hub, string) func() func() error {
			was := nowMode()
			return func() func() error {
				if was == "" {
					return nil
				}
				return func() error { return startMode(was) }
			}
		},
		"screen": func(*hub, string) func() func() error {
			was := screenLight()
			return func() func() error {
				if was == nil {
					return nil
				}
				return func() error {
					_, err := setScreenLight(json.RawMessage(fmt.Sprint(was.Value)))
					return err
				}
			}
		},
		"program-volume": func(*hub, string) func() func() error {
			was, err := mixer()
			return func() func() error {
				now, err2 := mixer()
				if err != nil || err2 != nil {
					return nil
				}
				changed := slices.DeleteFunc(was.Voices, func(v Voice) bool {
					return !slices.ContainsFunc(now.Voices, func(n Voice) bool { return n.Name == v.Name && (n.Level != v.Level || n.Mute != v.Mute) })
				})
				if len(changed) == 0 {
					return nil
				}
				return func() error {
					var errs []error
					for _, v := range changed {
						errs = append(errs, setProgramVolume(v.Name+"|"+strconv.Itoa(v.Level)))
						if v.Mute {
							errs = append(errs, setProgramVolume(v.Name+"|off"))
						}
					}
					return errors.Join(errs...)
				}
			}
		},
		"mic": func(*hub, string) func() func() error {
			was, _ := mixer()
			return func() func() error {
				now, _ := mixer()
				if was.Mic == nil || now.Mic == nil || *was.Mic == *now.Mic {
					return nil
				}
				return func() error {
					err := setMic(strconv.Itoa(was.Mic.Level))
					return errors.Join(err, setMic(map[bool]string{true: "off", false: "on"}[was.Mic.Mute]))
				}
			}
		},
		"bluetooth": func(*hub, string) func() func() error {
			if apart != "" {
				return func() func() error { return nil }
			}
			airReady()
			was, _ := airRadio("")
			return func() func() error {
				if now, _ := airRadio(""); was == "none" || now == was { // it may only have asked so far
					return nil
				}
				return func() error { return turnAir(was) }
			}
		},
		"awake": func(*hub, string) func() func() error {
			wake.Lock()
			was := wake.Plan
			wake.Unlock()
			return func() func() error {
				return func() error {
					wake.Lock()
					wake.Plan = was
					wake.Unlock()
					select {
					case holdChanged <- struct{}{}:
					default:
					}
					return nil
				}
			}
		},
		"quiet": func(h *hub, _ string) func() func() error {
			calm.Lock()
			was := calm.Plan
			calm.Unlock()
			return func() func() error {
				return func() error {
					calm.Lock()
					defer calm.Unlock()
					calm.Plan, calm.read = was, time.Time{}
					saveQuiet()
					err := keepQuiet()
					h.send("quiet", quietNow())
					return err
				}
			}
		},
		"remind": func(h *hub, _ string) func() func() error {
			had := flows().IDs()
			return func() func() error {
				added := slices.DeleteFunc(flows().IDs(), func(id string) bool { return slices.Contains(had, id) })
				if len(added) == 0 {
					return nil
				}
				return func() error {
					err := flows().Remove(added, time.Now())
					h.poke()
					return err
				}
			}
		},
		"finished": func(h *hub, name string) func() func() error {
			return func() func() error {
				id := myYear().Newest(strings.Join(strings.Fields(name), " "), time.Now())
				if id == "" {
					return nil
				}
				return func() error { return notFinished(id) }
			}
		},
		"layout": func(*hub, string) func() func() error {
			was, _ := arranged()
			return func() func() error {
				if now, _ := arranged(); slices.Equal(was, now) {
					return nil
				}
				return func() error { return placeWindows(was) }
			}
		},
		"layout-keep": func(_ *hub, name string) func() func() error {
			return func() func() error { return func() error { return forgetLayout(name) } }
		},
		"music-pause":    again("pause"),
		"music-next":     again("previous"),
		"music-previous": again("next"),
		"close-program": func(_ *hub, name string) func() func() error {
			return func() func() error { return func() error { return startAny(name) } }
		},
	}
}

// again is a way back that is one more press on the player.
func again(ability string) lookFirst {
	return func(h *hub, _ string) func() func() error {
		return func() func() error { return func() error { return h.drive("music", ability, "") } }
	}
}

type boxChange struct {
	ID   string `json:"id"`
	What string `json:"what"`
	When string `json:"when"`
	at   time.Time
	Job  string `json:"job,omitempty"` // the multi-step ask it belongs to
	back func() error
	said *correct.Case // the words it was done for, when the AI chose it from them
	seq  uint64
}

var boxDone struct {
	sync.Mutex
	last int
	list []boxChange // the newest last
}

// boxDo is do for a step the box runs: it keeps the way back.
func (h *hub) boxDo(what, name string) error {
	var after func() func() error
	if look := waysBack[what]; look != nil {
		after = look(h, name)
	}
	if err := h.doAI(what, name); err != nil {
		return err
	}
	if after != nil {
		if back := after(); back != nil {
			if kinds, ok := changedBy[what]; ok { // taking it back is the person's doing as much as making it was
				undo := back
				back = func() error { return duskgrassDid("", kinds, undo) }
			}
			h.boxKeep(stepWords(what, name), back)
		}
	}
	return nil
}

func (h *hub) boxKeep(what string, back func() error) {
	boxDone.Lock()
	boxDone.last++
	c := boxChange{ID: "b" + strconv.Itoa(boxDone.last), What: what, at: time.Now(), back: back, Job: inJob(), seq: changeSeq.Add(1)}
	if boxDone.list = append(boxDone.list, c); len(boxDone.list) > 30 {
		boxDone.list = boxDone.list[1:]
	}
	boxDone.Unlock()
	h.send("did", c)
}

// boxMark says where the list of changes stands, and boxSaid then puts the words on what was done since.
func boxMark() int {
	boxDone.Lock()
	defer boxDone.Unlock()
	return boxDone.last
}

func boxSaid(mark int, c *correct.Case) {
	boxDone.Lock()
	defer boxDone.Unlock()
	for i := range boxDone.list {
		if n, _ := strconv.Atoi(boxDone.list[i].ID[1:]); n > mark {
			boxDone.list[i].said = c
		}
	}
}

// boxBack takes one change back, once, and gives the words it was done for.
func boxBack(id string) (*correct.Case, error) {
	boxDone.Lock()
	i := slices.IndexFunc(boxDone.list, func(c boxChange) bool { return c.ID == id })
	if i < 0 {
		boxDone.Unlock()
		return nil, errors.New("That was taken back already")
	}
	c := boxDone.list[i]
	boxDone.list = slices.Delete(boxDone.list, i, i+1)
	boxDone.Unlock()
	if err := c.back(); err != nil {
		return nil, err
	}
	return c.said, nil
}

func (h *hub) boxRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /asked", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		boxDone.Lock()
		l := slices.Clone(boxDone.list)
		boxDone.Unlock()
		l = append(l, jobFiles()...)
		slices.SortFunc(l, func(a, b boxChange) int { return int(int64(b.seq) - int64(a.seq)) })
		for i := range l {
			if !l[i].at.IsZero() {
				l[i].When = l[i].at.Local().Format("15:04") // worked out now, so that one list is all in one time zone
			}
		}
		give(w, append([]boxChange{}, l...), nil)
	})
	mux.HandleFunc("POST /asked/undo-job", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Job string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		done, left, err := takeBackJob(b.Job)
		give(w, map[string]any{"done": done, "left": left}, err)
	})
	mux.HandleFunc("POST /asked/undo", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(b.ID, "f")); err == nil && strings.HasPrefix(b.ID, "f") {
			give(w, map[string]bool{"ok": true}, undo(n))
			return
		}
		said, err := boxBack(b.ID)
		if err == nil {
			h.offerTest(said, correct.Undo)
		}
		give(w, map[string]bool{"ok": true}, err)
	})
}

//go:build windows

package main

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"field/habits"
	"field/learn"
	"field/yes"
)

/* Something done the same way again and again is offered as a rule. It waits as one line among what waits on the person;
   "suggest a rule" asks. A yes makes the rule, and a no is kept, so that the program is not offered again. */

// saidOffers is what was already said about offers.
type saidOffers struct {
	No   []string `json:"no,omitempty"`
	Told []string `json:"told,omitempty"`
	Day  string   `json:"day,omitempty"` // of the last look
}

var habitDesk struct {
	sync.Mutex
	asking bool
}

func readOffered() (o saidOffers) {
	b, err := os.ReadFile(data("habits.json"))
	if err == nil {
		json.Unmarshal(b, &o)
	}
	return o
}

func writeOffered(o saidOffers) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return os.WriteFile(data("habits.json"), b, 0o600)
}

// mayOffer follows the two switches in Settings: learning from use, and offers.
func (h *hub) mayOffer() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.set.NoLearn && !h.set.NoOffers
}

// nextOffer is the surest habit that no rule does yet and that was not turned down.
func nextOffer(no []string, now time.Time) (habits.Offer, bool) {
	have, err := ownRules().List()
	if err != nil {
		return habits.Offer{}, false
	}
	for _, o := range habits.Find(learn.Read(data("log-old.jsonl"), data("log.jsonl")), now) {
		if !slices.Contains(no, o.Key()) && !habits.Has(have, o) {
			return o, true
		}
	}
	return habits.Offer{}, false
}

func habitWords(o habits.Offer) string {
	return o.Rule.Trigger() + ": " + ruleWords(o.Rule.Steps[0])
}

// noticeHabit looks once a day, and puts each new offer among what waits, once.
func (h *hub) noticeHabit(now time.Time) {
	if apart != "" || now.Hour() < 10 || !h.mayOffer() || !h.keeps("waiting") {
		return
	}
	habitDesk.Lock()
	defer habitDesk.Unlock()
	kept := readOffered()
	if kept.Day == now.Format("2006-01-02") {
		return
	}
	kept.Day = now.Format("2006-01-02")
	if o, ok := nextOffer(kept.No, now); ok && !slices.Contains(kept.Told, o.Key()) {
		kept.Told = append(kept.Told, o.Key())
		h.waitsNow("You often do this: " + habitWords(o) + ". Say “suggest a rule” to decide")
	}
	writeOffered(kept)
}

var suggest = regexp.MustCompile(`(?i)^(?:suggest (?:me )?(?:a )?rules?|(?:show )?(?:me )?my habits)\??$`)

// habitSaid asks about the next offer, and is nil for any other words.
func (h *hub) habitSaid(q string) *answer {
	if !suggest.MatchString(q) {
		return nil
	}
	say := func(s string) *answer { return &answer{Action: "answer", Say: s} }
	if !h.mayOffer() {
		return say("Offers are off. Learning from use and offers are both switches in Settings")
	}
	habitDesk.Lock()
	defer habitDesk.Unlock()
	o, ok := nextOffer(readOffered().No, time.Now())
	if !ok || habitDesk.asking {
		return say("Nothing to suggest now")
	}
	habitDesk.asking = true
	much := " days"
	if o.Rule.When == "mode" {
		much = " starts of the mode"
	}
	q1 := yes.Question{Title: "Make this a rule?", Yes: "Make it", Lines: []string{habitWords(o),
		"You did it on " + strconv.Itoa(o.Times) + " of " + strconv.Itoa(o.Out) + much + " lately",
		"A no is kept, and this is not suggested again"}}
	go h.awaitOffer(o, q1, time.Now())
	return say("Answer the question to decide")
}

// awaitOffer keeps the answer. A question nobody answered is not a no.
func (h *hub) awaitOffer(o habits.Offer, q yes.Question, asked time.Time) {
	ok, err := questions.Wait(context.Background(), q)
	habitDesk.Lock()
	defer habitDesk.Unlock()
	habitDesk.asking = false
	switch {
	case err != nil:
	case ok:
		ownRules().Add(o.Rule, time.Now())
		h.poke()
	case time.Since(asked) < 9*time.Minute: // the desk lets a question go after ten
		kept := readOffered()
		kept.No = append(kept.No, o.Key())
		writeOffered(kept)
	}
}

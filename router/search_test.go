package router

import "testing"

func TestSearchOnlyWhenAsked(t *testing.T) {
	for said, want := range map[string]int{
		"search for train times to Pune":                         SearchRun,
		"Please google how to send an email":                     SearchRun,
		"can you look up the weather":                            SearchRun,
		"find a pasta recipe online":                             SearchRun,
		"open notepad and search for lofi music":                 SearchRun,
		"what is the weather tomorrow":                           SearchAsk,
		"my salary is 100, is that fair":                         SearchAsk,
		"search my notes for the gate code":                      SearchAsk,
		"Send a WhatsApp to Sam saying I will be late":           SearchRefuse,
		"email my landlord that the rent is late":                SearchRefuse,
		"send this to Sam: search party at nine":                 SearchRefuse,
		"note that the online banking password is on the fridge": SearchRefuse,
		"tell Priya to look up the address":                      SearchRefuse,
		"message Alex on Telegram that I am outside":             SearchRefuse,
	} {
		if got := Search(said); got != want {
			t.Errorf("%q: %d, not %d", said, got, want)
		}
	}
}

// Package services is the web services most people use, so that each opens by its name when no program for it is installed.
// The list is fixed and built in: a name opens that one address and no other, nothing of the person's goes with it, and
// no account is connected. They sign in on the service's own page, as in any browser.
//
// The first ones follow what people use most: chat, social and video, email, AI and search, then the tools of work,
// learning, design and code.
package services

import (
	"slices"
	"strings"
)

// Service is one of them.
type Service struct {
	Name string   `json:"name"`
	Also []string `json:"also,omitempty"` // other names people say
	Kind string   `json:"kind"`
	URL  string   `json:"url"`
}

// List is all of them. The order is the order they are offered in.
var List = []Service{
	{Name: "WhatsApp", Kind: "Chat", URL: "https://web.whatsapp.com/"},
	{Name: "Messenger", Kind: "Chat", URL: "https://www.messenger.com/"},
	{Name: "Telegram", Kind: "Chat", URL: "https://web.telegram.org/"},
	{Name: "Discord", Kind: "Chat", URL: "https://discord.com/app"},
	{Name: "Facebook", Kind: "Social", URL: "https://www.facebook.com/"},
	{Name: "Instagram", Kind: "Social", URL: "https://www.instagram.com/"},
	{Name: "TikTok", Also: []string{"tik tok"}, Kind: "Social", URL: "https://www.tiktok.com/"},
	{Name: "Reddit", Kind: "Social", URL: "https://www.reddit.com/"},
	{Name: "X", Also: []string{"twitter"}, Kind: "Social", URL: "https://x.com/"},
	{Name: "LinkedIn", Also: []string{"linked in"}, Kind: "Social", URL: "https://www.linkedin.com/"},
	{Name: "YouTube", Also: []string{"you tube"}, Kind: "Video", URL: "https://www.youtube.com/"},
	{Name: "Netflix", Kind: "Video", URL: "https://www.netflix.com/"},
	{Name: "Spotify", Kind: "Music", URL: "https://open.spotify.com/"},
	{Name: "Gmail", Also: []string{"google mail"}, Kind: "Email", URL: "https://mail.google.com/"},
	{Name: "Outlook", Also: []string{"outlook mail", "hotmail"}, Kind: "Email", URL: "https://outlook.live.com/"},
	{Name: "ChatGPT", Also: []string{"chat gpt"}, Kind: "AI", URL: "https://chatgpt.com/"},
	{Name: "Gemini", Kind: "AI", URL: "https://gemini.google.com/"},
	{Name: "Claude", Kind: "AI", URL: "https://claude.ai/"},
	{Name: "Google Calendar", Kind: "Calendar", URL: "https://calendar.google.com/"},
	{Name: "Google Maps", Also: []string{"maps"}, Kind: "Maps", URL: "https://www.google.com/maps"},
	{Name: "Google Translate", Also: []string{"translate"}, Kind: "Language", URL: "https://translate.google.com/"},
	{Name: "Google Drive", Kind: "Files", URL: "https://drive.google.com/"},
	{Name: "Google Photos", Kind: "Photos", URL: "https://photos.google.com/"},
	{Name: "Google Docs", Kind: "Documents", URL: "https://docs.google.com/document/"},
	{Name: "Google Sheets", Kind: "Spreadsheets", URL: "https://docs.google.com/spreadsheets/"},
	{Name: "Google Slides", Kind: "Slides", URL: "https://docs.google.com/presentation/"},
	{Name: "Google Meet", Kind: "Meetings", URL: "https://meet.google.com/"},
	{Name: "Zoom", Kind: "Meetings", URL: "https://app.zoom.us/wc"},
	{Name: "Microsoft Teams", Also: []string{"teams", "ms teams"}, Kind: "Meetings", URL: "https://teams.microsoft.com/"},
	{Name: "Slack", Kind: "Work chat", URL: "https://app.slack.com/client"},
	{Name: "Notion", Kind: "Notes", URL: "https://www.notion.so/"},
	{Name: "Trello", Kind: "Tasks", URL: "https://trello.com/"},
	{Name: "Canva", Kind: "Design", URL: "https://www.canva.com/"},
	{Name: "Figma", Kind: "Design", URL: "https://www.figma.com/files/"},
	{Name: "Penpot", Kind: "Design", URL: "https://design.penpot.app/"},
	{Name: "GitHub", Also: []string{"git hub"}, Kind: "Code", URL: "https://github.com/"},
	{Name: "Wikipedia", Kind: "Reference", URL: "https://www.wikipedia.org/"},
}

// Find gives the service of exactly that name. A part of a name is not enough to open a website.
func Find(name string) (Service, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	i := slices.IndexFunc(List, func(s Service) bool { return strings.ToLower(s.Name) == name || slices.Contains(s.Also, name) })
	if i < 0 {
		return Service{}, false
	}
	return List[i], true
}

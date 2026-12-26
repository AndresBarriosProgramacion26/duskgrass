package flow

// FromOutside is the text of a reminder an AI from outside set. It stays in the words, so that wherever the reminder
// is shown, spoken or handed on later, it is never taken for the person's own.
func FromOutside(text string) string { return text + " (set by a connected AI)" }

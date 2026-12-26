# Privacy

Duskgrass has no account and no server of its own, and it sends its makers nothing about you or your PC.

## What it keeps, and where
In the `data` folder beside the program: your settings, the list of things done in Duskgrass (so it can learn what you usually do), your year of days and finished things, the browser's history, tabs and favourites, and a list of what AIs did (who, which tool and how it went, never the words). It also keeps a record of changes to this PC, your rules and lists, a map of the PC and, if you use those pages, your calendar's titles and times and the accounts it found. What you copied is held in memory only. Notes go to the notes folder you chose.

Removing Duskgrass deletes its `data` folder. Your notes and files stay. Tools it hands work to, such as Claude Code, may keep their own records.

## What leaves your PC
| When | What goes, and where |
|---|---|
| Once a day, released builds only | A request to GitHub for the list of releases. Settings, New versions, switches it off |
| You switch on Fill in missing details (off until you do) | A game's Steam number to Wikidata; an album and artist to MusicBrainz and the Cover Art Archive (pictures come from archive.org); an ISBN, or a title and author, to Open Library; a film or show title to Wikidata. The list of PC parts is fetched whole from pci-ids.ucw.cz. Never paths or file names. Answers stay in the `data` folder and are removed when you switch it off |
| You say yes to an AI in a cloud for the box | What you type there, the names of your modes, programs and games, the mode and volume, and the last things said in the box. Never notes or file names |
| You give a job to a cloud AI | Your words and what you chose to give it |
| You let another AI plug in | What it asks for and you allow. What is waiting for you, and file names, only after you have seen those lines |
| You open the World page | Requests to the news and alert sites listed there (USGS, GDACS, NASA, WHO, UN News, Global Voices, GDELT; BBC News and Al Jazeera only if you switch them on) and to feeds you add. They see this PC's address. Each can be switched off |
| You add a calendar | A request to the address your calendar is published at. Nothing is written to it |
| You ask to check your accounts for known leaks, after a yes | A request to Have I Been Pwned for its whole public list. Nothing about you is in it; the comparison is done on your PC |
| You turn on backups or services on your own server | What you back up, to your server over your own ssh |
| You first use dictation, after a yes | A download of the speech model. Speech is then turned into text on your PC |
| You browse or search | The pages you open, and your search words to the search engine (DuckDuckGo). The browser is Microsoft's WebView2, under Microsoft's terms and your Windows settings |
| You download, install or update something | The request to wherever it comes from, including Windows' package manager |
| You first ask for a picture, after a yes | A download of the drawing program and its models from GitHub and Hugging Face. Drawing then runs on your PC |
| You open your server's page | One read-only command, over your own ssh |
| You send a file to a phone | The file, over your own network, at a long address that lasts a few minutes. Up to 500 MB it crosses the network locked, with a key that is only in the code on your screen; someone who can change what passes on your network could still get round that. A larger file goes as plain HTTP, and you are told before |

Questions about this: open an issue, or for anything private use the Security tab.

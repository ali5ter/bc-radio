Output bc-radio-demo.gif

Set FontSize 13
Set Width 1280
Set Height 720
Set Padding 10
Set Shell bash

Hide
Type "cd .. && CGO_ENABLED=1 go build -o bc-radio ./cmd/bc-radio 2>/dev/null" Enter
Sleep 5s
Type `PS1="\[\e[38;5;63m\]❯\[\e[0m\] "` Enter
Type "clear" Enter
Sleep 200ms

# Launch with the adaptive theme at full volume (real audio plays while vhs
# renders). The index walk and the first stream fetch take variable real
# time: a warm page cache lands the walk in a few seconds, but a past-TTL
# cache re-fetches every followed band's pages sequentially, and a busy
# machine stretches that — and the cassette splash owns the screen until
# the track loads. So the launch waits hidden for the playing verb to
# appear in the header instead of guessing a margin: the gif opens on the
# radio playing, and a walk that takes longer than three minutes fails the
# render loudly rather than shipping a reel of build screen.
Hide
Type "./bc-radio -username ali5ter"
Sleep 600ms
Enter
Wait+Screen@180s /▶/
Sleep 1s
Show

# Space pauses — the bars hold exactly where the pause found them — then
# resumes.
Type " "
Sleep 2s
Type " "
Sleep 2s

# Cycle the visualizers: spectrum → particles → scope → interference →
# metaballs → kaleidoscope (the 6th in the cycle; the fullscreen then shows it).
Type "v"
Sleep 5s
Type "v"
Sleep 5s
Type "v"
Sleep 5s
Type "v"
Sleep 5s
Type "v"
Sleep 5s

# Fullscreen visualizer, then back.
Type "f"
Sleep 5s
Type "f"
Sleep 1s

# Radio off: the standing line goes plain and the up-next row goes blank —
# the app stops picking on its own. On again: the radio returns with its
# prepared draw.
Type "d"
Sleep 2s
Type "d"
Sleep 2s

# Library: alphabetical artists, newest-first releases — browse the three
# columns under the live playback header and queue an album.
Type "l"
Sleep 5s
Down
Sleep 400ms
Down
Sleep 400ms
Right
Sleep 500ms
Down
Sleep 500ms
Enter
Sleep 2s

# Search: / opens the prompt and the query narrows the list live across
# artists, albums and tracks; enter on the artist result jumps the browser
# to it — the albums column arrives newest first — then escape backs out.
Type "/"
Sleep 500ms
Type "gizz"
Sleep 2s
Enter
Sleep 3s
Escape
Sleep 2s

# Help overlay: the keybindings over the live screen, then out.
Type "?"
Sleep 5s
Type "?"
Sleep 1s
# q quits: the gradient wordmark banner and the thank-you (this vhs build
# types "ctrl+c" as literal characters, which would hit the repeat and
# library keys on the way through).
Type "q"
Sleep 5s

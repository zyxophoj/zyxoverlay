# DOS Makefile
# This spawns a msys shell to compile the overlay, hence the "WIN" and "NIX" paths

# Locations of installed stuff
MSYSCMD_WIN=C:\\msys64\\msys2_shell.cmd
TAR_WIN=$(SystemRoot)\System32\tar.exe
GO_NIX=/c/Program\ Files/Go/bin/go

zyxoverlay.exe: zyxoverlay.go twitch/twitch.go fight_club/fight_club.go video/video.go utils/utils.go batman_words/batman_words.go
	$(MSYSCMD_WIN) -defterm -mingw64 -no-start -here -c "$(GO_NIX) build zyxoverlay.go"

release: zyxoverlay.exe
	del zyxoverlay.zip
	$(TAR_WIN) -a -c -f zyxoverlay.zip zyxoverlay.exe zyxoverlay.ini browser_parasite.js README LICENSE images videos/readme.txt
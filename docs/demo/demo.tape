# Simple usage demo. From the repo root: vhs docs/demo/demo.tape
# Hidden setup builds fyaml and copies docs/demo/app into a temp dir.
# Files live in app/config/, not at the pack root, so each filename becomes a key.

Output docs/demo/demo.gif

Require go
Require tree

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 22
Set Width 1200
Set Height 700
Set Padding 24
Set TypingSpeed 45ms
Set Framerate 15

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && DEMO=$(mktemp -d) && cp -a docs/demo/app "$DEMO/app" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && echo token-$((30+3))`
Enter
Wait+Screen@180s /token-33/
Sleep 200ms
Type "clear"
Enter
Sleep 150ms
Show

Type "# A config folder, split into small files"
Enter
Sleep 250ms
Type@25ms "tree app"
Enter
Sleep 2s

Type@20ms "clear"
Enter
Sleep 200ms

Type@25ms "cat app/config/database.yml"
Enter
Sleep 2s

Type@20ms "clear"
Enter
Sleep 200ms

Type "# fyaml packs them into one YAML file"
Enter
Sleep 250ms
Type@25ms "fyaml app -o app.yml"
Enter
Sleep 400ms
Type@25ms "cat app.yml"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 200ms

Type "# brew install jksmth/tap/fyaml"
Enter
Sleep 2.2s

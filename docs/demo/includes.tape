# Includes, anchors, and scripts.
#
# A hidden setup packs examples/github-actions into ci.yml in a temp
# directory, so the first frame can show the 345-line file. The pack
# command is then shown again. Nothing is written into the repo.

Output docs/demo/includes.gif

Require go
Require tree

Set Shell "bash"
Set FontSize 20
Set Width 1200
Set Height 800
Set Padding 20
Set TypingSpeed 45ms
Set Framerate 12
Set Theme "Catppuccin Mocha"

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && DEMO=$(mktemp -d) && cp -a examples/github-actions/. "$DEMO/" && rm -f "$DEMO/README.md" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml && echo token-$((30+3))`
Enter
Wait+Screen@180s /token-33/
Sleep 200ms
Type "clear"
Enter
Sleep 300ms
Show

Type "# One 345-line workflow"
Sleep 550ms
Enter
Type@32ms "wc -l ci.yml"
Enter
Sleep 1.2s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# As small files"
Sleep 550ms
Enter
Type@32ms "tree"
Enter
Sleep 1.55s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type@32ms "cat workflow/jobs/test.yml"
Enter
Sleep 1.55s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# Keep scripts as real .sh files"
Sleep 550ms
Enter
Type@32ms "cat scripts/test.sh"
Enter
Sleep 1.55s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# Includes, cross-file anchors, original key order"
Sleep 550ms
Enter
Type@18ms "fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml"
Enter
Sleep 300ms
Type@32ms "cat ci.yml"
Enter
Sleep 2.5s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# brew install jksmth/tap/fyaml"
Sleep 1.1s
Enter
Sleep 300ms

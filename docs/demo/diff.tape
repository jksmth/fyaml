# Diff-friendly output.
#
# Setup is hidden: examples/github-actions is packed into ci.yml and
# committed. The one-line edit (contents: read -> write) happens inside
# Hide, so the first visible frame is the title and the source diff.
# Nothing is written into the repo.

Output docs/demo/diff.gif

Require go
Require git

Set Shell "bash"
Set FontSize 20
Set Width 1200
Set Height 800
Set Padding 20
Set TypingSpeed 45ms
Set Framerate 12
Set Theme "Catppuccin Mocha"

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && DEMO=$(mktemp -d) && cp -a examples/github-actions/. "$DEMO/" && rm -f "$DEMO/README.md" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && export GIT_PAGER=cat && export PAGER=cat && fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml && git init -q -b main && git config user.email demo@example.com && git config user.name demo && git config commit.gpgsign false && git add -A && git commit -q -m init && sed -i 's/contents: read/contents: write/' workflow/@workflow.yml && echo token-$((50+4))`
Enter
Wait+Screen@180s /token-54/
Sleep 200ms
Type "clear"
Enter
Sleep 300ms
Show

Type "# Change one small file"
Sleep 1.4s
Enter
Type@32ms "git diff workflow/@workflow.yml"
Enter
Sleep 3.4s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# Pack again"
Sleep 1.4s
Enter
Type@18ms "fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml"
Enter
Sleep 500ms

Type "# The change follows into ci.yml"
Sleep 1.4s
Enter
Type@32ms "git diff ci.yml"
Enter
Sleep 6s

Hide
Type "clear"
Enter
Sleep 100ms
Show

Type "# brew install jksmth/tap/fyaml"
Sleep 1.2s
Enter
Sleep 300ms

# Features demo. From the repo root: vhs docs/demo/features.tape
# Hidden setup builds fyaml, copies the GitHub Actions example into a temp
# dir, packs ci.yml, and commits only that file. The edit is hidden.
# --chroot is required: the includes live outside workflow/.

Output docs/demo/features.gif

Require go
Require tree
Require git

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1200
Set Height 800
Set Padding 20
Set TypingSpeed 40ms
Set Framerate 12

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && DEMO=$(mktemp -d) && cp -a examples/github-actions/. "$DEMO/" && rm -f "$DEMO/README.md" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && export GIT_PAGER=cat && export PAGER=cat && fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml && git init -q -b main && git config user.email demo@example.com && git config user.name demo && git config commit.gpgsign false && git add ci.yml && git commit -q -m init && echo token-$((40+2))`
Enter
Wait+Screen@180s /token-42/
Sleep 200ms
Type "clear"
Enter
Sleep 150ms
Show

Type "# One 345-line workflow"
Enter
Sleep 200ms
Type@25ms "wc -l ci.yml"
Enter
Sleep 1.6s

Type@20ms "clear"
Enter
Sleep 180ms

Type "# As small files"
Enter
Sleep 200ms
Type@25ms "tree"
Enter
Sleep 2.2s

Type@20ms "clear"
Enter
Sleep 180ms

Type@25ms "cat workflow/jobs/test.yml"
Enter
Sleep 2.2s

Type@20ms "clear"
Enter
Sleep 180ms

Type "# Keep scripts as real .sh files"
Enter
Sleep 200ms
Type@25ms "cat scripts/test.sh"
Enter
Sleep 2.2s

Type@20ms "clear"
Enter
Sleep 180ms

Type "# Includes, cross-file anchors, original key order"
Enter
Sleep 200ms
Type@18ms "fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml"
Enter
Sleep 400ms
Type@25ms "cat ci.yml"
Enter
Sleep 2.2s

Type@20ms "clear"
Enter
Sleep 180ms

Hide
Type@1ms `sed -i 's/contents: read/contents: write/' workflow/@workflow.yml`
Enter
Sleep 150ms
Type "clear"
Enter
Sleep 150ms
Show
Type "# Change one small file"
Enter
Sleep 250ms
Type@18ms "fyaml workflow --chroot . -m preserve --enable-includes --enable-anchors -o ci.yml"
Enter
Sleep 350ms
Type@25ms "git diff"
Enter
Sleep 5.5s

Type@20ms "clear"
Enter
Sleep 180ms

Type "# brew install jksmth/tap/fyaml"
Enter
Sleep 2.2s

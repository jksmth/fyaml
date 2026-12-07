# GitHub Actions demo. Run from the repository root: vhs docs/demo/demo.tape
# Hidden setup builds fyaml, copies the example into a fresh temp dir, packs
# ci.yml, and commits it. Nothing is written under .github/workflows.
# actionlint is pinned to v1.7.12 and installed only in the temp dir.

Output docs/demo/demo.gif

Require go
Require curl
Require tar
Require tree
Require git

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1200
Set Height 700
Set Padding 20
Set TypingSpeed 50ms
Set Framerate 12

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && curl -fsSL -o "$WORK/actionlint.tar.gz" https://github.com/rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_linux_amd64.tar.gz && tar -xzf "$WORK/actionlint.tar.gz" -C "$WORK" actionlint && DEMO=$(mktemp -d) && cp -a examples/github-actions/. "$DEMO/" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && export PS2='> ' && export GIT_PAGER=cat && fyaml workflow --chroot . --enable-includes --enable-anchors -m preserve -o ci.yml && git init -q -b main && git config user.email demo@example.com && git config user.name demo && git config commit.gpgsign false && git add -A && git commit -q -m init && echo token-$((40+2))`
Enter
Wait+Screen@180s /token-42/
Sleep 300ms
Type "clear"
Enter
Sleep 200ms
Show

# 0. Title. This is the loop start.
Type "# fyaml: split giant YAML into folders, compile it back deterministically"
Enter
Sleep 2s

Type@20ms "clear"
Enter
Sleep 300ms

# 1. The problem: one generated monolith, glimpsed deep in the file.
Type "# One 378-line workflow. Every change is a merge-conflict magnet."
Enter
Sleep 400ms
Type@15ms "wc -l ci.yml && nl -ba ci.yml | sed -n '230,242p'"
Enter
Sleep 3.4s

Type@20ms "clear"
Enter
Sleep 300ms

# 2. Organise: the folder, one job file, then the line counts.
Type "# Instead: small files, one per job"
Enter
Sleep 300ms
Type@15ms "tree -L 3 --noreport -I 'README.md|ci.yml'"
Enter
Sleep 2.8s

Type@20ms "clear"
Enter
Sleep 300ms

Type "# Each job keeps an anchor and an include"
Enter
Sleep 300ms
Type@15ms "cat workflow/jobs/test.yml"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

Type "# Line counts across the small files"
Enter
Sleep 300ms
Type@15ms "wc -l workflow/@workflow.yml workflow/jobs/*.yml shared/*.yml scripts/*.sh"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

# 3. Generate, then a real validator.
Type "# Compile it back into one file"
Enter
Sleep 300ms
Type@15ms "fyaml workflow --chroot . --enable-includes --enable-anchors -m preserve -o ci.yml"
Enter
Sleep 400ms
Type@15ms "actionlint ci.yml && echo 'workflow ok'"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

# 4. Same bytes, then one small edit and a short diff.
Type "# Same input, same output: byte-for-byte"
Enter
Sleep 300ms
Type@15ms "fyaml workflow --chroot . --enable-includes --enable-anchors -m preserve \"
Enter
Type@15ms "  -o ci.yml --check && echo 'no drift'"
Enter
Sleep 400ms
Type@15ms "git status"
Enter
Sleep 3.2s

Type@20ms "clear"
Enter
Sleep 300ms

Type "# Change one small file..."
Enter
Sleep 300ms
Type@15ms "sed -i 's/contents: read/contents: write/' workflow/@workflow.yml"
Enter
Sleep 300ms
Type@15ms "fyaml workflow --chroot . --enable-includes --enable-anchors -m preserve -o ci.yml"
Enter
Sleep 300ms
Type@15ms "git --no-pager diff --color -- ci.yml"
Enter
Sleep 3.6s

Type@20ms "clear"
Enter
Sleep 300ms

# 5. End frame. Hold so the loop end is obvious.
Type "# fyaml: brew install jksmth/tap/fyaml"
Enter
Sleep 3s

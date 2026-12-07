# Alert rules demo. Run from the repository root: vhs docs/demo/alert-rules.tape
# Hidden setup builds fyaml, copies the example into a fresh temp dir, packs
# rules.yml, and commits it. promtool is pinned to Prometheus v3.13.6 and
# installed only in the temp dir.

Output docs/demo/alert-rules.gif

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
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && curl -fsSL -o "$WORK/prom.tar.gz" https://github.com/prometheus/prometheus/releases/download/v3.13.6/prometheus-3.13.6.linux-amd64.tar.gz && tar -xzf "$WORK/prom.tar.gz" -C "$WORK" --strip-components=1 prometheus-3.13.6.linux-amd64/promtool && DEMO=$(mktemp -d) && cp -a examples/alert-rules/. "$DEMO/" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && export PS2='> ' && export GIT_PAGER=cat && fyaml rules --chroot . --enable-includes -m preserve -o rules.yml && git init -q -b main && git config user.email demo@example.com && git config user.name demo && git config commit.gpgsign false && git add -A && git commit -q -m init && echo token-$((50+3))`
Enter
Wait+Screen@180s /token-53/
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

# 1. The problem: one generated rules file, glimpsed deep in the file.
Type "# One 412-line rules file. Every change is a merge-conflict magnet."
Enter
Sleep 400ms
Type@15ms "wc -l rules.yml && nl -ba rules.yml | sed -n '180,192p'"
Enter
Sleep 3.4s

Type@20ms "clear"
Enter
Sleep 300ms

# 2. Organise: the folder, one team file, then the line counts.
Type "# Instead: small files, one per team"
Enter
Sleep 300ms
Type@15ms "tree -L 2 --noreport -I 'README.md|rules.yml'"
Enter
Sleep 2.8s

Type@20ms "clear"
Enter
Sleep 300ms

Type "# Shared labels live in one include"
Enter
Sleep 300ms
Type@15ms "cat teams/payments.yml"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

Type "# Line counts across the team files"
Enter
Sleep 300ms
Type@15ms "wc -l rules/prometheus.yml teams/*.yml shared/labels.yml"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

# 3. Generate, then promtool.
Type "# Compile it back into one file"
Enter
Sleep 300ms
Type@15ms "fyaml rules --chroot . --enable-includes -m preserve -o rules.yml"
Enter
Sleep 400ms
Type@15ms "promtool check rules rules.yml"
Enter
Sleep 3s

Type@20ms "clear"
Enter
Sleep 300ms

# 4. Same bytes, then one threshold edit and a short diff.
Type "# Same input, same output: byte-for-byte"
Enter
Sleep 300ms
Type@15ms "fyaml rules --chroot . --enable-includes -m preserve \"
Enter
Type@15ms "  -o rules.yml --check && echo 'no drift'"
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
Type@15ms "sed -i 's/> 0.05/> 0.08/' teams/payments.yml"
Enter
Sleep 300ms
Type@15ms "fyaml rules --chroot . --enable-includes -m preserve -o rules.yml"
Enter
Sleep 300ms
Type@15ms "git --no-pager diff --color -- rules.yml"
Enter
Sleep 3.6s

Type@20ms "clear"
Enter
Sleep 300ms

# 5. End frame. Hold so the loop end is obvious.
Type "# fyaml: brew install jksmth/tap/fyaml"
Enter
Sleep 3s

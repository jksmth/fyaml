# Alert rules demo. Run from the repository root: vhs docs/demo/alert-rules.tape
# Hidden setup builds fyaml, copies this example into a fresh temp dir, and
# installs a pinned promtool there.

Output docs/demo/alert-rules.gif

Require go
Require curl
Require tar
Require tree

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1200
Set Height 700
Set Padding 20
Set TypingSpeed 10ms

Hide
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && curl -fsSL -o "$WORK/prom.tar.gz" https://github.com/prometheus/prometheus/releases/download/v3.13.6/prometheus-3.13.6.linux-amd64.tar.gz && tar -xzf "$WORK/prom.tar.gz" -C "$WORK" --strip-components=1 prometheus-3.13.6.linux-amd64/promtool && DEMO=$(mktemp -d) && cp -a examples/alert-rules/. "$DEMO/" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && echo token-$((50+3))`
Enter
Wait+Screen@180s /token-53/
Sleep 300ms
Type "clear"
Enter
Sleep 200ms
Show

# Beat 1: one file per team
Type "tree -L 2"
Sleep 250ms
Enter
Sleep 2.4s

Type "clear"
Enter
Sleep 250ms

# Beat 2: groups is a list, each item included from a team file
Type "cat rules/prometheus.yml"
Sleep 250ms
Enter
Sleep 2.4s

Type "clear"
Enter
Sleep 250ms

# Beat 3: shared labels via !include
Type "cat teams/payments.yml"
Sleep 250ms
Enter
Sleep 3s

Type "clear"
Enter
Sleep 250ms

# Beat 4: pack and validate with pinned promtool
Type "fyaml rules --chroot . --enable-includes --mode preserve -o rules.yml"
Sleep 200ms
Enter
Sleep 1s

Type "promtool check rules rules.yml"
Sleep 200ms
Enter
Sleep 2.6s

Type "clear"
Enter
Sleep 250ms

# Beat 5: canonical sorts keys and drops the comment
Type "fyaml rules --chroot . --enable-includes --mode canonical | head -n 14"
Sleep 200ms
Enter
Sleep 2.8s

Type "clear"
Enter
Sleep 250ms

# Beat 6: preserve keeps authored order and the comment
Type "fyaml rules --chroot . --enable-includes --mode preserve | head -n 14"
Sleep 200ms
Enter
Sleep 3s

# GitHub Actions demo. Run from the repository root: vhs docs/demo/demo.tape
# Hidden setup builds fyaml, copies this example into a fresh temp dir, and
# installs a pinned actionlint there. Nothing is written under .github/workflows.

Output docs/demo/demo.gif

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
Type@1ms `WORK=$(mktemp -d) && go build -o "$WORK/fyaml" ./cmd/fyaml && curl -fsSL -o "$WORK/actionlint.tar.gz" https://github.com/rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_linux_amd64.tar.gz && tar -xzf "$WORK/actionlint.tar.gz" -C "$WORK" actionlint && DEMO=$(mktemp -d) && cp -a examples/github-actions/. "$DEMO/" && cd "$DEMO" && export PATH="$WORK:$PATH" && export PS1='> ' && echo token-$((40+2))`
Enter
Wait+Screen@180s /token-42/
Sleep 300ms
Type "clear"
Enter
Sleep 200ms
Show

# Beat 1: six jobs, shared steps, scripts
Type "tree -L 3"
Sleep 250ms
Enter
Sleep 2.6s

Type "clear"
Enter
Sleep 250ms

# Beat 2: scale of the split sources
Type "wc -l workflow/@workflow.yml workflow/jobs/*.yml shared/*.yml scripts/*.sh"
Sleep 250ms
Enter
Sleep 3s

Type "clear"
Enter
Sleep 250ms

# Beat 3: cross-file anchor and includes (not something cat or yq give you)
Type "cat workflow/jobs/test.yml"
Sleep 250ms
Enter
Sleep 3s

Type "clear"
Enter
Sleep 250ms

# Beat 4: pack. preserve keeps name / on / jobs in source order
Type "fyaml workflow --chroot . --enable-includes --enable-anchors -m preserve -o ci.yml"
Sleep 250ms
Enter
Sleep 1.2s

Type "clear"
Enter
Sleep 250ms

# Beat 5: payoff — name, on, jobs, anchor kept, includes expanded
Type "head -n 20 ci.yml"
Sleep 250ms
Enter
Sleep 3.4s

Type "clear"
Enter
Sleep 250ms

# Beat 6: one file, and actionlint accepts the aliases and includes
Type "wc -l ci.yml && actionlint ci.yml && echo workflow ok"
Sleep 250ms
Enter
Sleep 3s

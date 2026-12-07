# VHS tape for fyaml demo - GitHub Actions workflow example
# Run from repository root: vhs docs/demo/demo.tape

Output docs/demo/demo.gif

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 14
Set Width 1200
Set Height 700
Set Padding 20

# Build fyaml locally (hidden)
Hide
Type "go build -o ./fyaml ./cmd/fyaml 2>&1"
Enter
Sleep 3s
Type "export PATH=$PWD:$PATH"
Enter
Type "clear"
Enter
Show

# Demo starts
Type "# Split giant CI configs into organized folders"
Sleep 500ms
Enter
Sleep 800ms

Type "tree examples/github-actions"
Sleep 400ms
Enter
Sleep 2s

Type "cat examples/github-actions/jobs/test.yml"
Sleep 400ms
Enter
Sleep 2.5s

Type "# Pack into a single workflow file"
Sleep 400ms
Enter
Sleep 500ms

Type "fyaml examples/github-actions | head -25"
Sleep 400ms
Enter
Sleep 3.5s

Type "# One command. One file. Done."
Sleep 500ms
Enter
Sleep 1.5s

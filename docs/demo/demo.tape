# VHS tape for fyaml demo - GitHub Actions workflow example
# Run from repository root: vhs docs/demo/demo.tape

Output docs/demo/demo.gif

Set Shell bash
Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1200
Set Height 700
Set Padding 20

# Build fyaml and install actionlint (hidden)
Hide
Type "go build -o ./fyaml ./cmd/fyaml 2>&1"
Enter
Sleep 3s
Type "export PATH=$PWD:$PATH"
Enter
Type "mkdir -p .github/workflows"
Enter
Type "curl -sL https://raw.githubusercontent.com/rhysd/actionlint/main/scripts/download-actionlint.bash | bash 2>&1 >/dev/null"
Enter
Sleep 2s
Type "export PATH=$PWD:$PATH"
Enter
Type "clear"
Enter
Show

# Beat 1: Problem statement
Type "# Split giant CI configs into organized folders"
Sleep 500ms
Enter
Sleep 1s

Type "tree examples/github-actions -L 2"
Sleep 400ms
Enter
Sleep 2.5s

Type "clear"
Enter

# Beat 2: Show file content
Type "cat examples/github-actions/jobs/test.yml"
Sleep 400ms
Enter
Sleep 3s

Type "clear"
Enter

# Beat 3: Pack with preserve mode
Type "# Pack into a single workflow file"
Sleep 400ms
Enter
Sleep 500ms

Type "fyaml examples/github-actions --mode preserve -o .github/workflows/ci.yml"
Sleep 400ms
Enter
Sleep 1s

Type "clear"
Enter

# Beat 4: Show the result
Type "head -22 .github/workflows/ci.yml"
Sleep 400ms
Enter
Sleep 3.5s

Type "clear"
Enter

# Beat 5: Validate
Type "# Valid GitHub Actions workflow ✓"
Sleep 400ms
Enter
Sleep 500ms

Type "actionlint .github/workflows/ci.yml && echo 'Workflow is valid!'"
Sleep 400ms
Enter
Sleep 2s

# VHS tape for fyaml demo
# Run from repository root: cd /path/to/fyaml && vhs docs/demo/demo.tape

Output docs/demo/demo.gif

Set Shell bash
Set FontSize 16
Set Width 1200
Set Height 600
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

# Demo starts here
Type "# Organize config in folders, compile to one file"
Sleep 500ms
Enter
Sleep 500ms

Type "tree examples/basic"
Sleep 500ms
Enter
Sleep 1.5s

Type "echo '---'"
Sleep 200ms
Enter
Sleep 500ms

Type "fyaml examples/basic"
Sleep 500ms
Enter
Sleep 2.5s

Type "# That's it! One command, one file."
Sleep 500ms
Enter
Sleep 1s

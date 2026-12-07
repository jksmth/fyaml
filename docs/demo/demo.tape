# VHS documentation: https://github.com/charmbracelet/vhs

Output demo.gif

Require fyaml
Require tree

Set FontSize 16
Set Width 1200
Set Height 600
Set Padding 20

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
Sleep 2s

Type "# That's it! One command, one file."
Sleep 500ms
Enter
Sleep 1s

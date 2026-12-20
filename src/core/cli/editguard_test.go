package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestScriptedEdit(t *testing.T) {
	hits := []struct {
		name, cmd string
		tick      bool
	}{
		{"sed -i", "sed -i '' 's/a/b/' src/x.go", false},
		{"sed -i gnu", "sed -i 's/a/b/' src/x.go", false},
		{"sed -i suffix", "sed -i.bak 's/a/b/' src/x.go", false},
		{"sed in-place", "sed --in-place 's/a/b/' src/x.go", false},
		{"perl -pi", "perl -pi -e 's/a/b/' src/x.go", false},
		{"python heredoc", "python3 - <<'EOF'\nopen('src/x.go','w').write('x')\nEOF", false},
		{"python write_text", "python3 - <<'EOF'\nfrom pathlib import Path\nPath('src/x.go').write_text('x')\nEOF", false},
		{"cat heredoc", "cat > src/x.go <<'EOF'\nhi\nEOF", false},
		{"tee heredoc", "tee src/x.go <<'EOF'\nhi\nEOF", false},
		{"tick", "sed -i '' 's/- \\[ \\] 1.1/- [x] 1.1/' sdd/changes/a/phases/01.md", true},
		// edit-guard-scratch-heredoc S3, S4, S7, S8: what stays a hit.
		{"argv repo file", "python3 - src/x.go <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv unset variable", "python3 - \"$SCRATCH/out.json\" <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv missing index", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[2],'w').write('x')\nEOF", false},
		{"argv with -c", "python3 -c 'pass' /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv temp plus repo literal", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nopen('src/x.go','w').write('y')\nEOF", false},
		{"bound name repo file", "python3 -I - src/x.go <<'EOF'\nimport sys\nout = sys.argv[1]\nopen(out, 'w').write('x')\nEOF", false},
		{"variable set to repo dir", "S=src; cat > \"$S/a.md\" <<'EOF'\nhi\nEOF", false},
		{"variable never set", "cat > \"$S/a.md\" <<'EOF'\nhi\nEOF", false},
		// Found by the critic: a write qrtx cannot place keeps the hit.
		{"argv temp plus unseen write", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\np='src/a'\nopen(p,'w').write('y')\nEOF", false},
		{"argv r+ write to repo file", "python3 - /tmp/a src/b <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nopen(sys.argv[2],'r+').write('y')\nEOF", false},
		{"bound name rebound", "python3 - /tmp/a <<'EOF'\nimport sys\nout = sys.argv[1]\nout = 'src/x'\nopen(out,'w').write('x')\nEOF", false},
		{"second python heredoc", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF\npython3 - src/b <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"variable appended", "S=/tmp/x; S+=/../src; cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable as env prefix", "S=/tmp/x cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable in a subshell", "(S=/tmp/x); cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable set after use", "cat > $S/a <<'EOF'; S=/tmp/x\nhi\nEOF", false},
		{"mktemp under the repo", "S=$(mktemp -d src/XXXX); cat > $S/a <<'EOF'\nhi\nEOF", false},
		// edit-guard-heredoc-body S4, S5: a body another command reads is judged.
		{"bash body", "bash <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"perl body", "perl <<'EOF'\nsystem(\"sed -i 's/a/b/' src/f.go\");\nEOF", false},
		{"cat piped to bash", "cat <<'EOF' | bash\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cat piped to python", "cat <<'EOF' | python3 -\nopen('src/x.go','w').write('x')\nEOF", false},
		// S6: sed -i after a temp cat heredoc.
		{"sed after cat body", "cat > /tmp/a <<'EOF'\nhi\nEOF\nsed -i 's/a/b/' src/f.go", false},
		{"sed after double-quoted delimiter", "cat > /tmp/a <<\"EOF\"\nhi\nEOF\nsed -i 's/a/b/' src/f.go", false},
		{"sed after <<- body", "cat > /tmp/a <<-'EOF'\n\thi\n\tEOF\nsed -i 's/a/b/' src/f.go", false},
		// S7: text that only looks like an operator removes nothing.
		{"here-string", "grep x <<<\"EOF\"\nsed -i 's/a/b/' src/f.go", false},
		{"cat here-string", "cat <<<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"operator in quotes", "echo \"cat <<EOF\"\nsed -i 's/a/b/' src/f.go", false},
		{"cat operator in quotes", "cat \"<<'EOF'\"\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"arithmetic shift", "echo $((1<<2))\nsed -i 's/a/b/' src/f.go", false},
		{"cat arithmetic shift", "cat /tmp/$((1<<EOF))\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"operator in a comment", "cat /tmp/a # <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// S9: a body with no end line stays in the check.
		{"unterminated cat body", "cat > /tmp/a <<'EOF'\nhi\nsed -i 's/a/b/' src/f.go", false},
		// S10: a cat body that is run.
		{"bash -c over cat", "bash -c \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"eval over cat", "eval \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"python -c over cat", "python3 -c \"$(cat <<'EOF'\nopen('src/x.go','w').write('x')\nEOF\n)\"", false},
		{"bash over process substitution", "bash <(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)", false},
		{"continued into a pipe", "cat <<'EOF' \\\n| bash\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cat on its own line in bash -c", "bash -c \"$(\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		// S11: other ways a cat body runs or expands.
		{"unquoted delimiter", "cat > /tmp/n <<EOF\n$(sed -i 's/a/b/' src/f.go)\nEOF", false},
		{"cat into process substitution", "cat <<'EOF' > >(bash)\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"tee into process substitution", "tee >(bash) <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cat into a descriptor", "cat <<'EOF' >&3\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"subshell piped to bash", "(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n) | bash", false},
		{"brace group piped to bash", "{\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n} | bash", false},
		{"loop piped to bash", "for i in 1; do\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\ndone | bash", false},
		{"case arm piped to bash", "case x in\nx)\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n;;\nesac | bash", false},
		{"stdout sent to bash by exec", "exec > >(bash)\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cat redefined", "cat() { bash; }\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"PATH exported", "export PATH=/tmp/x:$PATH\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"PATH appended", "PATH+=:/tmp/x\ncat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// Found by the critic: a body written to a repo file stays in the check.
		{"cat redirect after operator to repo file", "cat <<'EOF' > src/x.go\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cat glued redirect to repo file", "cat <<'EOF' >./src/x.go\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"tee to repo file", "tee -a src/x.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"git alias", "git -c alias.x=\"!$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\" x", false},
		{"eval after git", "git status; eval \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		// edit-guard-heredoc-chains S7: a chained segment that runs its body.
		{"eval after &&", "git add -A && eval \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"bash -c after &&", "mkdir -p /tmp/x && bash -c \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"chained cat piped to bash", "true; cat <<'EOF' | bash\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// S8: a cd the guard cannot trust, or a repo target.
		{"cd repo dir", "cd src && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd back", "cd /tmp && cd - && cat > a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd then dotdot", "cd /tmp && cat > ../src/a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd to variable", "cd /tmp && cd \"$X\" && cat > a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd then semicolon", "cd /tmp/nope; cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd after ||", "true || cd /tmp && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd TMPDIR then semicolon", "cd \"$TMPDIR\"; tee a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"mkdir then repo target", "mkdir -p /tmp/x && cat > src/a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd inside quotes", "echo \"x && cd /tmp && y\" && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// Found by the critic: cd spelled with quotes or chdir, a quoted .., --edi.
		{"cd spelled with quotes", "cd /tmp && c\"\"d src && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"chdir after cd", "cd /tmp && chdir src && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"quoted dotdot target", "cd /tmp && cat > a/\"..\"/b <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"commit --edi", "git commit --edi -m \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"commit -F - --ed", "git commit --ed -F - <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"cd in a subshell", "(cd /tmp) && cat > a.go <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// S9: an earlier segment that can redefine cat.
		{"alias then cat", "alias cat=x; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"PATH then cat", "PATH=/x:$PATH; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"eval alias then cat", "eval \"alias cat=x\"; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"command eval then cat", "command eval 'cat(){ bash; }'; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"trap then cat", "trap 'bash' DEBUG; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"BASH_CMDS then cat", "BASH_CMDS[cat]=/bin/bash; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"functions then cat", "functions[cat]=bash; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"zsh path then cat", "path=(/x $path); cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"source then cat", "source ./x.sh; cat > /tmp/a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// S10: text outside the body, or a lone &.
		{"sed after the operator", "cat > /tmp/a <<'EOF' && sed -i 's/a/b/' src/f.go\nhi\nEOF", false},
		{"lone & after cat", "cat > /tmp/a <<'EOF' & bash\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// S11: a second segment that writes a repo file.
		{"temp then repo heredoc", "cat > /tmp/a <<'EOF' && cat > src/b.go <<'EOF2'\nsed -i x src/f.go\nEOF\nsed -i y src/f.go\nEOF2", false},
		// S12: descriptors, ||, git -c, an editor that runs the body.
		{"temp cat to stderr", "cat > /tmp/a <<'EOF' >&2\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"git -c commit", "git -c alias.x=y commit -m \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"cat || bash", "cat > /tmp/a <<'EOF' || bash\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"GIT_EDITOR with -F -", "GIT_EDITOR=bash git commit -e -F - <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		{"commit -e -m", "git commit -e -m \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"commit -em", "git commit -em \"$(cat <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF\n)\"", false},
		{"git config then -F -", "git config core.editor bash && git commit -F - <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF", false},
		// edit-guard-quoted-message S3, S5, S6, S7: what stays a hit.
		{"msg subst", "git commit -m \"fix $(sed -i 's/a/b/' f.go)\"", false},
		{"msg backtick", "git commit -m \"fix `sed -i 's/a/b/' f.go`\"", false},
		{"msg then sed", "git commit -m \"x\" && sed -i 's/a/b/' f.go", false},
		{"sed then msg", "sed -i 's/a/b/' f.go ; git commit -m \"x\"", false},
		{"msg piped to sed", "git commit -m \"x\" | sed -i 's/a/b/' f.go", false},
		{"zsh (e) flag", "git commit -m \"${(e)${:-\\$(sed -i s/a/b/ f)}}\"", false},
		{"non-message subst stops cutting", "echo \"$(date)\"; git commit -m \"sed -i s/a/b/ f\"", false},
		{"msg subst stops cutting", "git commit -m \"$(date)\" && git commit -m \"sed -i s/a/b/ f\"", false},
		{"author not a message", "git commit --author \"sed -i s/a/b/ f\" -m x", false},
		{"bash -c", "bash -c \"sed -i s/a/b/ f\"", false},
		{"eval outer dq", "eval \"git commit -m 'x'; sed -i s/a/b/ f\"", false},
		{"echo git commit", "echo git commit -m \"sed -i s/a/b/ f\"", false},
		{"git -c alias", "git -c alias.x='!sed -i s/a/b/ f' commit -m y", false},
		{"unterminated before msg", "echo don't; git commit -m \"sed -i s/a/b/ f\"", false},
		{"ansi-c before msg", "echo $'a'; git commit -m \"sed -i s/a/b/ f\"", false},
		{"comment before msg", "echo a # b\ngit commit -m \"sed -i s/a/b/ f\"", false},
		{"heredoc before msg", "cat <<'EOF' > /tmp/x\nhi\nEOF\ngit commit -m \"sed -i s/a/b/ f\"", false},
	}
	for _, c := range hits {
		hit, tick := scriptedEdit(c.cmd)
		if !hit || tick != c.tick {
			t.Errorf("%s: hit=%v tick=%v, want hit tick=%v", c.name, hit, tick, c.tick)
		}
	}
	misses := []struct{ name, cmd string }{
		{"sed -n", "sed -n 1,5p x.go"},
		{"sed -n with -i text", "sed -n 's/a/-i/p' x.go"},
		{"grep", "grep -rn foo src"},
		{"go test", "go test ./..."},
		{"tmp cat", "cat > /tmp/x.txt <<'EOF'\nhi\nEOF"},
		{"tmp python", "python3 - <<'EOF'\nopen('/tmp/x.txt','w').write('x')\nEOF"},
		{"cat read", "cat src/x.go"},
		{"empty", ""},
		// edit-guard-scratch-heredoc S1, S2, S6, S7, S8: scratch writes.
		{"argv temp", "python3 -I - /private/tmp/x/out.json <<'EOF'\nimport sys\nopen(sys.argv[1],\"w\").write(\"x\")\nEOF"},
		{"argv flags quotes and a command before", "cd src && python3 -u - /tmp/in '/var/folders/a b/out' <<'EOF'\nimport sys\nfrom pathlib import Path\nPath(sys.argv[2]).write_text(\"x\")\nEOF"},
		{"argv only read", "python3 - src/in.go <<'EOF'\nimport sys\nsrc = open(sys.argv[1]).read()\nopen('/tmp/o','w').write(src)\nEOF"},
		{"bound name temp", "python3 -I - /private/tmp/x/o <<'EOF'\nimport sys\nout = sys.argv[1]\nopen(out, 'w').write('x')\nEOF"},
		{"bound Path temp", "python3 -I - /tmp/o <<'EOF'\nimport sys\nfrom pathlib import Path\nout = Path(sys.argv[1])\nout.write_text('x')\nEOF"},
		{"argv variable set in the command", "S=/private/tmp/x/scratchpad; python3 -I - \"$S/out.json\" <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF"},
		{"cat into variable set in the command", "S=/private/tmp/x; cat > \"${S}/a.md\" <<'EOF'\nhi\nEOF"},
		{"cat into mktemp variable", "S=\"$(mktemp -d)\" && cat > \"$S/a.md\" <<'EOF'\nhi\nEOF"},
		// edit-guard-heredoc-body S1, S2, S3, S8, S12: a cat or tee body is data.
		{"scratch script mentions sed -i", "cat > /private/tmp/x/a.py <<'EOF'\nRE = r\"sed -i|perl -pi\"\nEOF\npython3 -I /private/tmp/x/a.py"},
		{"note mentions cat to a repo file", "cat > /tmp/notes.md <<'EOF'\nRun cat > src/main.go <<X to write it\nEOF"},
		{"doc shows python that writes", "cat > /tmp/doc.md <<'EOF'\nUse python for it:\nopen(\"out.txt\", \"w\").write(\"x\")\nEOF"},
		{"tee body mentions sed -i", "tee -a /tmp/log.md <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"backslash delimiter", "cat > /tmp/a.md <<\\EOF\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"two data bodies", "cat > /tmp/a <<'A'\nsed -i x src/f.go\nA\ncat > /tmp/b <<'B'\nperl -pi -e x src/f.go\nB"},
		{"git commit message", "git commit -m \"$(cat <<'EOF'\nStop flagging sed -i in bodies\nEOF\n)\""},
		{"gh pr body", "gh pr create --title t --body \"$(cat <<'EOF'\nStop flagging sed -i in bodies\nEOF\n)\""},
		// edit-guard-heredoc-chains S1, S2: a chained data heredoc.
		{"mkdir then temp cat", "mkdir -p /tmp/x && cat > /tmp/x/a.py <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"temp cat then &&", "cat > /tmp/a <<'EOF' && echo ok\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"temp cat then ;", "cat > /tmp/a <<'EOF'; echo ok\nsed -i 's/a/b/' src/f.go\nEOF"},
		// S3: the usual commit chain.
		{"add && commit", "git add -A && git commit -m \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\""},
		{"add ; commit", "git add -A; git commit -m \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\""},
		{"add && commit && push", "git add -A && git commit -m \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\" && git push"},
		// S4: a relative target after a literal temp cd.
		{"cd tmp then cat", "cd /tmp && cat > a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"cd private tmp then tee", "cd /private/tmp/x && tee a <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF"},
		// S5: git -C, -am, -F -, gh --body-file -.
		{"git -C commit", "git -C /repo commit -m \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\""},
		{"commit -am", "git commit -am \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\""},
		{"commit -F -", "git commit -F - <<'EOF'\nStop flagging sed -i\nEOF"},
		{"commit --file=-", "git add -A && git commit --file=- <<'EOF'\nStop flagging sed -i\nEOF"},
		{"gh --body-file -", "gh pr create --title t --body-file - <<'EOF'\nStop flagging sed -i\nEOF"},
		// S6: 2>&1 on either side of the operator.
		{"2>&1 after operator", "cat > /tmp/a <<'EOF' 2>&1\nsed -i 's/a/b/' src/f.go\nEOF"},
		{"2>&1 before operator", "cat > /tmp/a 2>&1 <<'EOF'\nsed -i 's/a/b/' src/f.go\nEOF"},
		// edit-guard-quoted-message S1, S2, S4, S7: a plain quoted message is data.
		{"msg dq", "git commit -m \"Stop flagging sed -i\""},
		{"msg sq", "git commit -m 'Stop flagging sed -i'"},
		{"msg add && commit -q", "git add a b && git commit -q -m \"Edit guard: sed -i in messages\""},
		{"msg after ;", "git add a; git commit -m \"sed -i\""},
		{"msg -am", "git commit -am \"sed -i\""},
		{"msg --message=", "git commit --message=\"sed -i\""},
		{"msg git -C", "git -C dir commit -m \"sed -i\""},
		{"msg tag", "git tag -a v1 -m \"sed -i\""},
		{"msg notes", "git notes add -m 'sed -i'"},
		{"msg env prefix", "GIT_AUTHOR_NAME=x git commit -m \"sed -i\""},
		{"msg two -m", "git commit -m \"sed -i\" -m \"perl -pi -e x\""},
		{"msg gh", "gh pr create --title \"sed -i\" --body \"perl -pi\""},
		{"msg escaped backtick", "git commit -m \"use \\`sed -i\\` less\""},
		{"msg then push", "git commit -m \"sed -i\" && git push"},
		{"msg with << inside", "git commit -m \"x <<EOF\" && git commit -m \"sed -i\""},
	}
	for _, c := range misses {
		if hit, _ := scriptedEdit(c.cmd); hit {
			t.Errorf("%s: should not be a scripted edit", c.name)
		}
	}
}

func bashHook(t *testing.T, cwd, tool, cmd string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"cwd":             cwd,
		"tool_name":       tool,
		"tool_input":      map[string]string{"command": cmd},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditGuardHook(t *testing.T) {
	clearRepoEnv(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, qrtx.RepoConfigFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	chdir(t, outside)

	runHook := func(stdin string) string {
		t.Helper()
		withHookStdin(t, stdin)
		out, errOut, err := run(t, "sync", "edit-guard", "--hook")
		if err != nil || errOut != "" {
			t.Fatalf("edit-guard: err %v stderr %q", err, errOut)
		}
		return out
	}

	// S6: a scripted edit gets one reminder naming the Edit tool.
	out := runHook(bashHook(t, project, "Bash", "sed -i '' 's/a/b/' src/x.go"))
	var got struct {
		Out struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %q", out)
	}
	if got.Out.Event != "PostToolUse" || !strings.Contains(got.Out.Context, "Edit tool") {
		t.Fatalf("reminder = %q", out)
	}
	if strings.Contains(got.Out.Context, "qrtx change tick") {
		t.Fatalf("a plain edit should not mention tick: %q", got.Out.Context)
	}

	// S7: a checkbox tick also names the tick command.
	out = runHook(bashHook(t, project, "Bash", "sed -i '' 's/\\[ \\] 1.1/[x] 1.1/' sdd/changes/a/change.sdd.md"))
	if !strings.Contains(out, "qrtx change tick") {
		t.Fatalf("tick reminder = %q", out)
	}

	// S8: empty input, bad JSON and another tool print nothing.
	for name, in := range map[string]string{
		"empty":      "",
		"bad json":   "{nope",
		"other tool": bashHook(t, project, "Edit", "sed -i 's/a/b/' x"),
		"no edit":    bashHook(t, project, "Bash", "go test ./..."),
	} {
		if out := runHook(in); out != "" {
			t.Errorf("%s: printed %q", name, out)
		}
	}

	// edit-guard-scratch-heredoc S1: a scratch file passed as an argument is no edit.
	if out := runHook(bashHook(t, project, "Bash", "python3 -I - /private/tmp/x/out.json <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF")); out != "" {
		t.Errorf("argv scratch write printed %q", out)
	}

	// edit-guard-heredoc-body S1: a scratch script whose body mentions sed -i is no edit.
	if out := runHook(bashHook(t, project, "Bash", "cat > /private/tmp/x/a.py <<'EOF'\nRE = r\"sed -i|perl -pi\"\nEOF\npython3 -I /private/tmp/x/a.py")); out != "" {
		t.Errorf("cat body mentioning sed -i printed %q", out)
	}

	// edit-guard-heredoc-chains S3: a chained commit message that mentions sed -i is no edit.
	if out := runHook(bashHook(t, project, "Bash", "git add -A && git commit -m \"$(cat <<'EOF'\nStop flagging sed -i\nEOF\n)\" && git push")); out != "" {
		t.Errorf("chained commit message printed %q", out)
	}

	// edit-guard-quoted-message S2: a plain quoted message that mentions sed -i is no edit.
	if out := runHook(bashHook(t, project, "Bash", "git add a b && git commit -q -m \"Edit guard: sed -i in messages\"")); out != "" {
		t.Errorf("quoted commit message printed %q", out)
	}

	// S10: outside a project the hook is silent.
	if out := runHook(bashHook(t, outside, "Bash", "sed -i 's/a/b/' x")); out != "" {
		t.Errorf("outside a project printed %q", out)
	}

	// S10: edit_guard: off silences it.
	if err := os.WriteFile(filepath.Join(project, qrtx.RepoConfigFile), []byte("edit_guard: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := runHook(bashHook(t, project, "Bash", "sed -i 's/a/b/' x")); out != "" {
		t.Errorf("edit_guard off printed %q", out)
	}
}

#!/bin/sh
set -eu

# Regenerate cmd/gorcs from internal/cli via:
#   GOTOOLCHAIN=auto go generate ./internal/cli
# The pinned generator uses Go 1.26 while the application still builds with Go 1.24.

generator=github.com/arran4/go-subcommand/cmd/gosubc@v0.0.36
temp_dir=$(mktemp -d .gosubc.XXXXXX)
trap 'rm -rf "$temp_dir"' EXIT
go run "$generator" template export --output "$temp_dir/templates"

# Older gorcs accepts both -name and --name, even after a positional
# argument. Keep that grammar for leaf actions, while routing command names
# and their arguments to subcommands before parsing child flags.
overlay="$temp_dir/overlay"
mkdir -p "$overlay/cmd/cli-parsers"
# Preserve clean's Boolean -q and short flag groups alongside GNU -qREV.
# The new long option uses two dashes so its name cannot hide a short flag group.
awk '
    /^[[:space:]]*arg := args\[i\]$/ {
        print
        print "{{- $cleanCommand := false }}"
        print "{{- if not .IsAppRoot }}{{ $cleanCommand = eq .SubCommandFunctionName \"Clean\" }}{{ end }}"
        print "{{- if $cleanCommand }}"
        print "{{- $switches := \"\" }}"
        print "{{- $valueFlags := \"h\" }}"
        print "{{- range .Parameters }}{{ if and (not .IsPositional) (not .HasGenerator) (not .HasConstructor) (not .Inherited) (not .UsesMixedBinding) }}"
        print "{{- $flag := . }}"
        print "{{- $aliases := list .Name }}{{ range .FlagAliases }}{{ $aliases = append $aliases . }}{{ end }}"
        print "{{- range $aliases }}{{ if eq (len .) 1 }}"
        print "{{- if and $flag.IsBool (not $flag.OptionalValue) }}{{ $switches = printf \"%s%s\" $switches . }}{{ else }}{{ $valueFlags = printf \"%s%s\" $valueFlags . }}{{ end }}"
        print "{{- end }}{{ end }}{{ end }}{{ end }}"
        print "\t\tif revision, ok := cli.AttachedCleanQuietRevision(arg, {{printf \"%q\" $switches}}, {{printf \"%q\" $valueFlags}}); ok {"
        print "\t\t\targ = \"--quiet-revision=\" + revision"
        print "\t\t}"
        print "{{- end }}"
        quietRevisions++
        next
    }
    /^[[:space:]]*case \{\{ range \$i, \$n := \$uniqueLongs \}\}/ {
        print
        print "{{- if and $cleanCommand (eq $param.Name \"quietRevision\") }}"
        print "\t\t\t\tc.quiet = true"
        print "{{- end }}"
        quietFlags++
        next
    }
    /^[[:space:]]*dashDashSeen = true$/ {
        print "{{- if not .IsAppRoot }}"
        print
        print "{{- end }}"
        delimiters++
        next
    }
    /^[[:space:]]*if strings.HasPrefix\(arg, "--"\) \{$/ {
        print "\t\tif strings.HasPrefix(arg, \"-\") && !strings.HasPrefix(arg, \"--\") && arg != \"-\" {"
        print "\t\t\tname, _, assigned := strings.Cut(arg[1:], \"=\")"
        print "\t\t\tif len(name) > 1 || assigned {"
        print "\t\t\t\tif name == \"help\""
        print "{{- range .Parameters }}"
        print "{{- if and (not .IsPositional) (not .HasGenerator) (not .HasConstructor) (not .Inherited) (not .UsesMixedBinding) (not (and $cleanCommand (eq .Name \"quietRevision\"))) -}}"
        print " || name == \"{{.Name}}\"{{$paramName := .Name}}{{range .FlagAliases}}{{if ne . $paramName}} || name == \"{{.}}\"{{end}}{{end}}"
        print "{{- end }}{{- end }} {"
        print "\t\t\t\t\targ = \"-\" + arg"
        print "\t\t\t\t}"
        print "\t\t\t}"
        print "\t\t}"
        longFlags++
    }
    /\$longs = append \$longs/ {
        gsub(/{{- if gt \(len .Name\) 1 }}|{{ if gt \(len .\) 1 }}/, "")
        sub(/{{ end }}/, "")
        longNames++
    }
    /remainingArgs = append\(remainingArgs, args\[i:\]\.\.\.\)/ {
        if (getline nextLine != 1 || nextLine !~ /^[[:space:]]*break$/) exit 1
        print "{{- if .IsAppRoot }}"
        print
        print nextLine
        print "{{- else }}"
        print "{{- if .SubCommands }}"
        print "\t\t\tif _, subcommand := c.SubCommands[arg]; len(remainingArgs) == 0 && subcommand {"
        print "\t\t\t\tremainingArgs = append(remainingArgs, args[i:]...)"
        print "\t\t\t\tbreak"
        print "\t\t\t}"
        print "{{- end }}"
        print "\t\t\tremainingArgs = append(remainingArgs, arg)"
        print "{{- end }}"
        positionals++
        next
    }
    { print }
    END { if (quietRevisions != 1 || quietFlags != 1 || delimiters != 1 || longFlags != 1 || longNames != 2 || positionals != 1) exit 1 }
' "$temp_dir/templates/cmd/cli-parsers/gnu.gotmpl" > "$overlay/cmd/cli-parsers/gnu.gotmpl"

# Before regeneration, errors parsing the application's own flags used
# flag.ExitOnError (status 2). Subcommand failures kept status 1.
awk '
    /errors.Is\(err, cmd.ErrUsage\)/ {
        print "\tvar usage *cmd.UsageError"
        print "\tif errors.As(err, &usage) && usage.CommandPath == \"gorcs\" && usage.Kind != cmd.UsageUnknownCommand {"
        print "\t\treturn 2"
        print "\t}"
        replacements++
    }
    { print }
    END { if (replacements != 1) exit 1 }
' "$temp_dir/templates/cmd/process.go.gotmpl" > "$overlay/cmd/process.go.gotmpl"

go run "$generator" generate --dir ../.. --path internal/cli --clean --force \
    --emit-go-generate=false --timestamp=false --project-provenance=false \
    --regenerate-command 'go generate ./internal/cli' --replace-template "internal/cli/$overlay"

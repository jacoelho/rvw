#!/bin/sh
# Run once per participant. Each review has a private seed beside its disposable repository.
set -eu
umask 077
reviewer=${1-1}
case "$reviewer" in
    ''|0*|*[!0-9]*|?????*) echo 'Use a reviewer number from 1 through 9999' >&2; exit 2 ;;
esac
api_tasks="api-range api-embedded api-missing api-text"
file_tasks="file-command file-method file-test file-text"
root=$(mktemp -d /private/tmp/rvw-pilot.XXXXXXXX)
printf '%s\n' "$root"
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES

for variant in A B; do
    case "$variant" in
        A) first=Read second=Write base=base member=Extra host=Buffer value=3 ;;
        B) first=Pull second=Push base=stream member=Flush host=Queue value=7 ;;
    esac
    for task in $api_tasks $file_tasks; do
        trial=$root/$task-$variant
        mkdir -p "$trial/repo"
        cd "$trial/repo"
        git init -q
        printf 'module example.org/pilot\n\ngo 1.22\n' >go.mod
        printf '%s\n' '{"comments":[{"target":"review","body":"Replace with your source-linked finding."}]}' >../seed.json
        case "$task" in
            api-range)
                printf 'package lib\nfunc %s() {}\nfunc %s() {}\n' "$first" "$second" >api.go ;;
            api-embedded)
                printf 'package lib\ntype %s struct{}\nfunc (%s) %s() {}\n' "$base" "$base" "$member" >base.go
                printf 'package lib\ntype %s struct{ %s }\ntype Local struct{ %s }\nfunc (Local) %s() {}\n' "$host" "$base" "$base" "$member" >host.go ;;
            api-missing)
                printf 'package lib\nfunc %s() {}\n' "$first" >only.go ;;
            file-command)
                printf 'package main\nfunc main() { println(limit()) }\nfunc limit() int {\n return %s\n}\n' "$value" >main.go ;;
            file-method)
                printf 'package lib\ntype Parser struct{}\ntype %s struct{}\nfunc (Parser) %s() int { return 1 }\nfunc (%s) %s() int { return %s }\n' "$host" "$first" "$host" "$first" "$value" >methods.go ;;
            file-test)
                printf 'package lib\nimport "testing"\nfunc Test%s(t *testing.T) {\n if got() != %s { t.Fail() }\n}\nfunc got() int { return %s }\n' "$first" "$value" "$value" >lib_test.go ;;
            file-text)
                printf 'Title = Queue settings\nCapacity = %s\n' "$((value*10))" >settings.txt ;;
            api-text)
                printf 'Title = %s\nAttempts = %s\n' "$task" "$value" >settings.txt ;;
        esac
        git add -A
        git -c user.name=Pilot -c user.email=pilot@example.org -c commit.gpgsign=false commit -qm before
        case "$task" in
            api-range)
                printf 'package lib\nfunc %s(string) {}\nfunc %s(int) {}\n' "$first" "$second" >api.go
                printf '%s\n' '{"comments":[{"target":"review","body":"Replace with your source-linked finding."}],"interface":[{"name":"Operations","impact":"compatible","old":{"path":"api.go","start":2,"end":3},"new":{"path":"api.go","start":2,"end":3}}]}' >../seed.json ;;
            api-embedded)
                printf 'package lib\ntype %s struct{}\n' "$base" >base.go ;;
            api-missing)
                printf 'package !\n' >only.go ;;
            file-command)
                printf 'package main\nfunc main() { println(limit()) }\nfunc limit() int {\n return -%s\n}\n' "$value" >main.go ;;
            file-method)
                printf 'package lib\ntype Parser struct{}\ntype %s struct{}\nfunc (Parser) %s() int { return 1 }\nfunc (%s) %s() int { return -%s }\n' "$host" "$first" "$host" "$first" "$value" >methods.go ;;
            file-test)
                printf 'package lib\nimport "testing"\nfunc Test%s(t *testing.T) {\n if got() != -%s { t.Fail() }\n}\nfunc got() int { return %s }\n' "$first" "$value" "$value" >lib_test.go ;;
            file-text)
                printf 'Title = Queue settings\nCapacity = %s\n' "$((value*10+5))" >settings.txt ;;
            api-text)
                printf 'Title = %s\nAttempts = %s\n' "$task" "$((value+1))" >settings.txt ;;
        esac
    done
done

{
    echo 'reviewer,path,task,variant,ui,order,seconds,correct_source,misses,false_claims,noticed_unavailable,edited_comment_delivered,failure,timeout'
    for tasks in "$api_tasks" "$file_tasks"; do
        order=0
        for pass in 0 1; do
            i=0
            for task in $tasks; do
                order=$((order+1))
                candidate=$(((reviewer+i+pass)%2))
                if [ "$candidate" = 1 ]; then ui=candidate; else ui=baseline; fi
                if [ $(((reviewer/2+i/2+candidate)%2)) = 0 ]; then variant=A; else variant=B; fi
                printf '%s,%s,%s,%s,%s,%s,,,,,,,,\n' "$reviewer" "${task%%-*}" "$task" "$variant" "$ui" "$order"
                i=$((i+1))
            done
        done
    done
} >"$root/observations.csv"

# Kills every process that carries the mark, until none is left: end_tree <mark> <uid> <gid>
# Root in a box may not read the environment of the operator's processes, so both ids look.
mark=$1
uid=$2
gid=$3
passes=0
empty=0
LC_ALL=C
export LC_ALL

# Standard input always matches, last: without that line the search did not run to its end.
search() {
    printf 'searched\0' | "$@" grep -lszxF -e "$mark" -e searched -- /proc/[0-9]*/environ -
}

while :; do
    found=$(
        search setpriv --reuid "$uid" --regid "$gid" --clear-groups
        search env
    )

    searches=0
    marked=
    for word in $found; do
        case $word in
        "(standard") searches=$((searches + 1)) ;;
        /proc/*)
            pid=${word#/proc/}
            marked="$marked ${pid%/environ}"
            ;;
        esac
    done

    if [ "$searches" -ne 2 ]; then
        echo "could not look for the processes of the tree" >&2
        exit 1
    fi

    if [ -z "$marked" ]; then
        empty=$((empty + 1))
        if [ "$empty" -ge 3 ]; then
            exit 0
        fi
    else
        empty=0
        kill -9 $marked 2>/dev/null
    fi

    passes=$((passes + 1))
    if [ "$passes" -ge 50 ]; then
        echo "could not confirm that the tree ended" >&2
        exit 1
    fi

    sleep 0.05
done

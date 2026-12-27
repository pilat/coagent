# Makes the container usable for the operator's id, at every start:
# prepare_box <uid> <gid> <folder that a mount made under HOME>...
set -eu
uid=$1
gid=$2
shift 2

for tool in cut grep setpriv sleep; do
    command -v "$tool" >/dev/null || { echo "the image has no $tool" >&2; exit 1; }
done

if ! cut -d: -f3 /etc/passwd | grep -qx "$uid"; then
    echo "coagent:x:$uid:$gid::$HOME:/bin/sh" >>/etc/passwd
fi

helper=/usr/local/libexec/coagent-root
mkdir -p /usr/local/libexec /usr/local/bin
cp "$(command -v setpriv)" "$helper"
chmod 4755 "$helper"

cat >/usr/local/bin/sudo <<'SUDO'
#!/bin/sh
while :; do
    case ${1-} in
    -E | -H | -n | -S) shift ;;
    --) shift; break ;;
    *) break ;;
    esac
done
exec /usr/local/libexec/coagent-root --reuid 0 --regid 0 --clear-groups -- env "$@"
SUDO
chmod 755 /usr/local/bin/sudo

# The name of the zone stays Local, which schedules store.
if [ -e /run/coagent/localtime ]; then
    ln -sfn /run/coagent/localtime /etc/localtime
fi

chown "$uid:$gid" "$HOME" "$@"

# Makes the container usable for the operator's id, at every start:
# prepare_box <uid> <gid> <folder that a mount made under HOME>...
set -eu
uid=$1
gid=$2
shift 2

for tool in cut grep readlink setpriv sleep; do
    command -v "$tool" >/dev/null || { echo "the image has no $tool" >&2; exit 1; }
done

helper=/usr/local/libexec/coagent-root
bundle=/usr/local/share/coagent-ca-bundle.crt
for path in /etc /etc/passwd "$helper" /usr/local/bin/sudo "$bundle" "$HOME" "$@"; do
    if [ "$(readlink -m "$path")" != "$path" ]; then
        echo "$path leads through a link in the box; remove the container, then its volume if needed" >&2
        exit 1
    fi
done

if ! cut -d: -f3 /etc/passwd | grep -qx "$uid"; then
    echo "coagent:x:$uid:$gid::$HOME:/bin/sh" >>/etc/passwd
fi

mkdir -p /usr/local/libexec /usr/local/bin
cp "$(command -v setpriv)" "$helper"
chmod 4755 "$helper"

cat >/usr/local/bin/sudo <<'SUDO'
#!/bin/sh
while :; do
    case ${1-} in
    -E | -H | -n | -S) shift ;;
    --) shift; break ;;
    -*)
        echo "sudo supports only -E -H -n -S and --" >&2
        exit 2
        ;;
    *) break ;;
    esac
done
if [ "${SSL_CERT_FILE-}" = /usr/local/share/coagent-ca-bundle.crt ]; then
    export GIT_SSL_CAINFO=$SSL_CERT_FILE
fi
exec /usr/local/libexec/coagent-root --reuid 0 --regid 0 --clear-groups -- env -u GIT_CONFIG_SYSTEM -- "$@"
SUDO
chmod 755 /usr/local/bin/sudo

# The image's own authorities stay, because only the hosts of box.secrets answer with coagent's.
if [ -e /run/coagent/egress-ca.pem ]; then
    store=/etc/ssl/certs/ca-certificates.crt
    [ -e "$store" ] || store=/dev/null
    mkdir -p "$(dirname "$bundle")"
    cat /run/coagent/egress-ca.pem "$store" >"$bundle"
    chmod 644 "$bundle"
fi

# The name of the zone stays Local, which schedules store.
if [ -e /run/coagent/localtime ]; then
    ln -sfn /run/coagent/localtime /etc/localtime
fi

chown "$uid:$gid" "$HOME" "$@"

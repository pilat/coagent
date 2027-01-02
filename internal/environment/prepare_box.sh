# Makes the container usable for the operator's id, at every start:
# prepare_box <uid> <gid> <folder that a mount made under HOME>...
set -eu
uid=$1
gid=$2
shift 2

for tool in bash cut grep readlink setpriv sleep; do
    command -v "$tool" >/dev/null || { echo "the image has no $tool; use an image with $tool installed" >&2; exit 1; }
done

# BusyBox has a setpriv that knows no --reuid; no agent could be ended in such a box.
setpriv --reuid "$uid" --regid "$gid" --clear-groups true 2>/dev/null ||
    { echo "the image's setpriv cannot change the user; use an image with util-linux installed" >&2; exit 1; }

helper=/usr/local/libexec/coagent-root
profile=/etc/profile.d/00-coagent-path.sh
bundle=/usr/local/share/coagent-ca-bundle.crt
ssh_config=/etc/ssh/ssh_config.d/00-coagent.conf
require_unlinked() {
    if [ "$(readlink -m "$1")" != "$1" ]; then
        echo "$1 leads through a link in the box; remove the container, then its volume if needed" >&2
        exit 1
    fi
}

for path in /etc /etc/passwd "$profile" "$helper" /usr/local/bin/sudo "$bundle" "$HOME" "$@"; do
    require_unlinked "$path"
done

# A copy, because ssh refuses settings that belong to neither root nor its own user.
if [ -e /run/coagent/ssh_config ]; then
    require_unlinked "$ssh_config"
    rm -f "$ssh_config"
    mkdir -p "$(dirname "$ssh_config")"
    cat /run/coagent/ssh_config >"$ssh_config"
    chmod 644 "$ssh_config"
elif [ -f "$ssh_config" ] && [ "$(readlink -m "$ssh_config")" = "$ssh_config" ]; then
    rm -f "$ssh_config"
fi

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

# Debian's login shells drop the PATH that the image sets for its tools.
mkdir -p "$(dirname "$profile")"
image_path=$PATH
{
    printf "PATH='"
    while [ "${image_path#*\'}" != "$image_path" ]; do
        printf '%s' "${image_path%%\'*}" "'\\''"
        image_path=${image_path#*\'}
    done
    printf "%s':\$PATH\nexport PATH\n" "$image_path"
} >"$profile"
chmod 644 "$profile"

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

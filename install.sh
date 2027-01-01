#!/bin/bash
# Installs Peer-1 on a Sipeed NanoKVM Pro (Desk) with its stock software: the Peernet client as the service peernet and this
# program as the service peer1. It is run as root on the device. Run again, it updates both programs. The config file and the
# data of the client stay as they are, and so does the data folder of this program.
#
# The files come from the latest release of this repository and from the latest release of the Peernet client. PEER1_SOURCE and
# CLIENT_SOURCE set other addresses to download them from, for example those of an earlier release.

set -o errexit -o errtrace -o nounset -o pipefail

PEER1_SOURCE=${PEER1_SOURCE:-https://github.com/PeernetOfficial/NanoKVM-Peer-1/releases/latest/download}
CLIENT_SOURCE=${CLIENT_SOURCE:-https://github.com/PeernetOfficial/Cmd/releases/latest/download}

# fail prints why the install stops and ends the script.
fail() {
    echo "install.sh: $*" >&2
    exit 1
}

trap 'echo "install.sh: stopped by the failed command in line $LINENO" >&2' ERR

# download stores files of a release in a new folder and checks each against the file SHA256SUMS of the release.
# Parameters: address of the release, folder, names of the files.
download() {
    local address=$1 folder=$2 file
    mkdir "$folder"
    for file in SHA256SUMS "${@:3}"; do
        curl --fail --silent --show-error --location --output "$folder/$file" "$address/$file" || fail "no file $address/$file"
    done
    for file in "${@:3}"; do
        (cd "$folder" && awk -v file="$file" '$2 == file || $2 == "*" file' SHA256SUMS | sha256sum --check --status) || fail "$file of $address does not match its SHA256SUMS"
    done
}

# status prints the HTTP status code of a request, and 000 without an answer. Parameters: those of curl.
status() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 5 "$@" || true
}

# waitFor runs a command every second until it succeeds, for up to 30 seconds.
waitFor() {
    local try
    for ((try = 0; try < 30; try++)); do
        "$@" && return
        sleep 1
    done
    return 1
}

configCreated() { [ -s /opt/peernet/Config.yaml ]; }
clientAnswers() { [ "$(status --header @"$TEMP/header" http://127.0.0.1:112/status)" = 200 ]; }
pageServed() { [[ "$(ss --no-header --listening --tcp --numeric --processes 'sport = :443')" == *'"Peer-1"'* ]] && [ "$(status --insecure https://127.0.0.1/)" = 200 ]; }

[ "$(id -u)" = 0 ] || fail "it has to be run as root"
[ "$(dpkg-query --show --showformat='${Status}' kvmcomm 2>/dev/null)" = "install ok installed" ] || fail "this is not a NanoKVM Pro with its stock software: the package kvmcomm is not installed"
[ -f /etc/kvm/server.yaml ] || fail "this is not a NanoKVM Pro with its stock software: there is no /etc/kvm/server.yaml"

# All files are downloaded and checked before anything on the device is changed.
TEMP=$(mktemp --directory)
trap 'rm -rf "$TEMP"' EXIT

echo "Downloading Peer-1 and the Peernet client"
download "$PEER1_SOURCE" "$TEMP/peer1" Peer-1-linux-arm64 peer1.service peernet.service 99-peer1.rules kvm_ui
download "$CLIENT_SOURCE" "$TEMP/client" Peernet-linux-arm64

echo "Installing the Peernet client as the service peernet"
id peernet >/dev/null 2>&1 || useradd --system --home-dir /opt/peernet --shell /usr/sbin/nologin peernet
install --directory --mode=750 --owner=peernet --group=peernet /opt/peernet
install --mode=755 --owner=peernet --group=peernet "$TEMP/client/Peernet-linux-arm64" /opt/peernet/Peernet
install --mode=644 "$TEMP/peer1/peernet.service" /etc/systemd/system/peernet.service
systemctl daemon-reload
systemctl enable --quiet peernet
systemctl restart peernet

# At its first start the client creates its config file, with the API switched off. The API is switched on with a random key,
# and this program gets the key in the file "api key" of its data folder. The key is passed in files only, as every user of the
# device can read the parameters of a running program.
install --directory --mode=700 /opt/peer1
waitFor configCreated || fail "the client did not create its config file; journalctl -u peernet shows what it printed"
if grep -q '^APIListen: \[\]$' /opt/peernet/Config.yaml; then
    systemctl stop peernet
    KEY=$(</proc/sys/kernel/random/uuid)
    echo "s/^APIKey: .*/APIKey: $KEY/" >"$TEMP/key.sed"
    echo "APIKey: $KEY" >"$TEMP/key line"
    sed -i -e 's/^APIListen: \[\]$/APIListen: ["127.0.0.1:112"]/' -f "$TEMP/key.sed" /opt/peernet/Config.yaml
    grep -q '^APIListen: \["127.0.0.1:112"\]$' /opt/peernet/Config.yaml || fail "the setting APIListen of /opt/peernet/Config.yaml could not be set"
    grep -q --line-regexp --fixed-strings --file="$TEMP/key line" /opt/peernet/Config.yaml || fail "the setting APIKey of /opt/peernet/Config.yaml could not be set"
    (umask 077 && echo "$KEY" >"/opt/peer1/api key")
    systemctl start peernet
fi

echo "Installing Peer-1 as the service peer1"
install --mode=755 "$TEMP/peer1/Peer-1-linux-arm64" /opt/peer1/Peer-1
install --mode=644 "$TEMP/peer1/peer1.service" /etc/systemd/system/peer1.service
install --mode=644 "$TEMP/peer1/99-peer1.rules" /etc/udev/rules.d/99-peer1.rules
systemctl daemon-reload

# The web page of the stock software moves from port 443 to 8443 and its redirect from HTTP from port 80 to 8080. Its web server
# is started again, so that port 443 is free.
if grep -q -E '^    (http: 80|https: 443)$' /etc/kvm/server.yaml; then
    sed -i -e 's/^    http: 80$/    http: 8080/' -e 's/^    https: 443$/    https: 8443/' /etc/kvm/server.yaml
    systemctl try-restart nanokvm
fi

# The script kvm_ui takes the place of the stock screen program, which is moved aside. The stock software is started again, so
# that it runs the script.
if ! cmp --silent "$TEMP/peer1/kvm_ui" /kvmcomm/ui/kvm_ui; then
    if [ "$(dpkg-divert --truename /kvmcomm/ui/kvm_ui)" = /kvmcomm/ui/kvm_ui ]; then
        dpkg-divert --local --rename --add /kvmcomm/ui/kvm_ui
    fi
    install --mode=755 "$TEMP/peer1/kvm_ui" /kvmcomm/ui/kvm_ui
    systemctl restart kvmcomm
fi

# The service peer1 is started by the screen of the device, which the rule makes known to systemd.
udevadm control --reload
udevadm trigger /dev/fb0
systemctl restart peer1

echo "Checking that both run"
[ -s "/opt/peer1/api key" ] || fail "the API of the client is switched on, but there is no file /opt/peer1/api key with its key"
echo "x-api-key: $(<"/opt/peer1/api key")" >"$TEMP/header"
waitFor clientAnswers || fail "the client does not answer a request that has the API key; journalctl -u peernet shows what it printed"
[ "$(status http://127.0.0.1:112/status)" = 401 ] || fail "the client answers a request that has no API key"
waitFor pageServed || fail "Peer-1 does not serve its web page on port 443; journalctl -u peer1 shows what it printed"

echo "Peer-1 is installed. Its web page is at https://$(hostname)/"
[ -s /opt/peer1/password ] || echo "Set the password of the web page with: /opt/peer1/Peer-1 -password"

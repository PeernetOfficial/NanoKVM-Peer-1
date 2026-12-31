# NanoKVM-Peer-1

Peer-1 is a Peernet peer on a [Sipeed NanoKVM Pro](https://github.com/sipeed/NanoKVM-Pro) (Desk). This program runs on the stock system of the device and drives its mini screen of 320x172 pixels. It shows the text "Peernet" at start and then the state of the Peernet client that runs on the same device. It also serves a web page with the console of the client.

Turning the dial switches between the pages:

| Page      | Shows                                                                    |
|-----------|--------------------------------------------------------------------------|
| Status    | Whether the client is connected, and the count of peers in its peer list |
| Peers     | The count of root peers and of other peers in the peer list              |
| This peer | The Peer ID of the client, and the version and height of its blockchain  |

## Peernet client

The state comes from the API of [Cmd](https://github.com/PeernetOfficial/Cmd), the Peernet client. The client runs on the device as the service `peernet`, as a user of its own. It starts when the device starts and is started again when it ends. Its API listens on the loopback address and answers only a request that has the API key.

The client, its config file and its data are in `/opt/peernet`. The folder is readable by the user `peernet` only, as the config file holds the private key of the peer. To install it, as root on the device, with `peernet.service` of this repository in the current folder:

```
useradd --system --home-dir /opt/peernet --shell /usr/sbin/nologin peernet
mkdir --mode=750 /opt/peernet
curl -L -o /opt/peernet/Peernet-linux-arm64 https://github.com/PeernetOfficial/Cmd/releases/latest/download/Peernet-linux-arm64
curl -L -o /opt/peernet/SHA256SUMS https://github.com/PeernetOfficial/Cmd/releases/latest/download/SHA256SUMS
(cd /opt/peernet && sha256sum --check --ignore-missing SHA256SUMS)
mv /opt/peernet/Peernet-linux-arm64 /opt/peernet/Peernet
rm /opt/peernet/SHA256SUMS
chmod 755 /opt/peernet/Peernet
chown -R peernet:peernet /opt/peernet
cp peernet.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now peernet
```

The line with `sha256sum` must print `Peernet-linux-arm64: OK` before the lines after it are entered. `systemctl status peernet` shows the state of the service and `journalctl -u peernet` what the client printed.

At its first start the client creates its config file, with the API switched off. The next commands switch the API on with a random key, and give the key to this program in the file `api key` of its data folder:

```
until [ -s /opt/peernet/Config.yaml ]; do sleep 1; done
systemctl stop peernet
KEY=$(cat /proc/sys/kernel/random/uuid)
sed -i -e 's/^APIListen: \[\]/APIListen: ["127.0.0.1:112"]/' -e "s/^APIKey: .*/APIKey: $KEY/" /opt/peernet/Config.yaml
mkdir -p --mode=700 /opt/peer1
(umask 077 && echo "$KEY" > "/opt/peer1/api key")
systemctl start peernet
```

To check, a few seconds later:

```
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:112/status
curl -s -o /dev/null -w "%{http_code}\n" -H "x-api-key: $KEY" http://127.0.0.1:112/status
```

The first line must print `401` and the second `200`. The key is in the config file and not a parameter of the client, as every user of the device can read the parameters of a running program.

## Build

```
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o Peer-1 .
```

## Use

On the device, as root, with the stock screen program stopped:

```
./Peer-1
```

| Parameter        | Default         | Meaning                                                                                    |
|------------------|-----------------|--------------------------------------------------------------------------------------------|
| `-api`           | `127.0.0.1:112` | IP:Port of the API of the Peernet client                                                   |
| `-web <IP:Port>` |                 | Serves the web page on this address, for example `:8443`. Without it no web page is served |
| `-data <folder>` | `/opt/peer1`    | Folder for the stored password, the certificate of the web page and the API key            |
| `-password`      |                 | Sets the password of the web page and exits                                                |
| `-png <folder>`  |                 | Writes the pages of the screen as PNG files into the folder and exits. Runs on any system  |

The program draws to the framebuffer `/dev/fb0` and switches the backlight on. It requests what the page shows from the client every 2 seconds. When it is stopped, it leaves the screen dark.

At its start the program reads the API key of the client from the file `api key` of the data folder and sends it with every request to the client. Without the file it sends no key.

After 60 seconds without input the screen sleeps: it is dark and nothing is requested from the client. Turning or pressing the dial or touching the screen wakes it.

## Web page

With the parameter `-web` the program serves a web page over HTTPS, for example at `https://<address of the device>:8443/` for `-web :8443`. The page asks for a password and then shows the console of the Peernet client: what the client prints, and a line to enter its commands. A login lasts 24 hours, or until the program is started again or the password is changed.

The console is the one the client offers on its API. The program passes the connection of a browser that is logged in on to it, with the API key, and closes it within 5 seconds after the login ends. The browser does not get the key.

The password is set on the device, as root:

```
./Peer-1 -password
```

The program asks for the new password twice and does not show it. It stores a key derived from the password (PBKDF2 with HMAC-SHA256, 600000 iterations and a random salt) in the file `password` of the data folder, not the password itself. Until a password is set, nobody can log in.

The certificate of the page is self-signed, so the browser warns at the first visit. The program creates it at the first start with `-web`, for the host name of the device, in the files `certificate.pem` and `certificate key.pem` of the data folder. Other files with these names are used as they are.

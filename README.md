# NanoKVM-Peer-1

Peer-1 is a Peernet peer on a [Sipeed NanoKVM Pro](https://github.com/sipeed/NanoKVM-Pro) (Desk). This program runs on the stock system of the device and drives its mini screen of 320x172 pixels. It shows the text "Peernet" at start and then the state of the Peernet client that runs on the same device.

## Peernet client

The state comes from the API of [Cmd](https://github.com/PeernetOfficial/Cmd), the Peernet client. Cmd runs on the device with its API on the loopback address:

```
./Cmd -webapi=127.0.0.1:112
```

## Build

```
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o Peer-1 .
```

## Use

On the device, as root, with the stock screen program stopped:

```
./Peer-1
```

| Parameter       | Default         | Meaning                                                                      |
|-----------------|-----------------|------------------------------------------------------------------------------|
| `-api`          | `127.0.0.1:112` | IP:Port of the API of the Peernet client                                     |
| `-png <folder>` |                 | Writes the pages as PNG files into the folder and exits. Runs on any system. |

The program draws to the framebuffer `/dev/fb0` and switches the backlight on. It requests the status from the client every 2 seconds. When it is stopped, it leaves the screen dark.

After 60 seconds without input the screen sleeps: it is dark and the status is not requested. Turning or pressing the dial or touching the screen wakes it.

# Volvo Remote Access

An open replacement for part of Volvo On Call, for cars with the Sensus head unit (IHU, Windows Embedded Compact 7). Your car reports to **a server of your own**, and your phone shows it. No Volvo cloud, no other company.

**0.1.0-beta. Not tried in a car yet**, only on a PC and in an emulator of the unit's processor.

> [!CAUTION]
> Unofficial, and not affiliated with or endorsed by Volvo. Unofficial software can damage the head unit; you use it at your own risk. Do not use it while driving. **It cannot call for help**: keep Volvo's own SOS service if you have it.

| On the phone | A trip | In the car |
|---|---|---|
| <img src="docs/screenshots/phone.png" alt="Where the car is parked, an open door and the fuel" width="240"> | <img src="docs/screenshots/trip.png" alt="The way of a trip as a line on the map" width="240"> | <img src="docs/screenshots/car.png" alt="The app in the car says that it is connected" width="300"> |

(The map is left blank in these pictures.)

## What it does

| | |
|---|---|
| Where the car is parked, and since when | yes |
| Trips, with the way on a map | yes |
| A destination from the phone to the car's navigation | yes, when the car is next online; somebody in the car has to tap Navigate |
| Doors, tailgate, windows, sunroof, range | read from the unit's own values, worked out on one XC40 with a 3.2, see [below](#the-values-of-the-car) |
| Tyre pressure | only if the car measures it |
| Lock, unlock, heat, start the engine | **no**. The unit does not let an app do it |
| Reach the car while it sleeps | **no**. The phone shows what was last known, and how old it is |

If the car goes online through your phone, it is offline as soon as you walk away with it. The app sends at least every 10 seconds while it has something new, so the place where you parked is normally there already. What did not get out is kept in the car and sent on the next trip.

## How it fits together

    car app  ->  VPN app in the car  ->  your phone's internet  ->  WireGuard at home  ->  server  <-  your phone

- `car/`: the app for the head unit. It uses the tunnel of the app [VPN](https://github.com/nis057489/sensusvpn) and never goes online by itself.
- `server/`: one small container with a SQLite file. It is also the phone app, a web page that you put on the home screen.
- [docs/protocol.md](docs/protocol.md): what they say to each other.

## 1. The server

It needs Docker, on the router or anything else at home that WireGuard leads to.

    git clone https://github.com/nis057489/volvo-remote-access
    cd volvo-remote-access
    cp .env.example .env        # then set PASSWORD and LISTEN_IP in it
    docker compose up -d

`LISTEN_IP` is the router's own address at home, such as `192.168.1.1`. **Do not leave it out or use 0.0.0.0 on a router**: Docker would open the port to the internet, past the router's firewall.

The image is made for amd64, arm64 and arm/v7. If it cannot be downloaded, `docker compose build` makes it from the source. To build for a router on another computer:

    docker buildx build --platform linux/arm64 -t ghcr.io/nis057489/volvo-remote-access:latest -o type=docker,dest=vra.tar server
    # copy vra.tar over, then on the router:  docker load -i vra.tar

**On an OpenWrt or GL.iNet router** it is simpler without a Docker network: the server then listens on the router's address itself, the router's own firewall guards it, and Docker does not have to change the firewall (`option iptables '0'` in `/etc/config/dockerd`):

    docker run -d --name volvo-remote-access --restart unless-stopped --network host --env-file /etc/volvo-remote-access.env \
      -v volvo-remote-access:/data --read-only --cap-drop ALL --security-opt no-new-privileges ghcr.io/nis057489/volvo-remote-access:latest

with `PASSWORD=...` and `LISTEN=192.168.1.1:8090` in that file.

If WireGuard runs in a container of its own, its clients have to be able to reach `LISTEN_IP`. From a phone in the VPN, `http://192.168.1.1:8090/api/health` has to answer `{"ok":true}`.

| Setting | |
|---|---|
| `PASSWORD` | for the phone app, at least 8 characters. A new one signs out all phones |
| `LISTEN` | address and port inside the container, `:8090` if not set |
| `KEEP_DAYS` | how long trips and values are kept, 365 if not set |
| `MAP_TILES`, `MAP_CREDIT` | another map, as `https://.../{z}/{x}/{y}.png`, and whose it is |

## 2. The phone

Away from home, the phone needs WireGuard too. Open `http://192.168.1.1:8090`, sign in, and add the page to the home screen.

The phone loads the map from OpenStreetMap, which therefore sees which area you look at. `MAP_TILES` changes that. **Walk to it** opens your maps app with the car's position.

## 3. The car

1. Install and connect the app [VPN](https://github.com/nis057489/sensusvpn). The server's address has to be among its allowed addresses.
2. Install Volvo Remote Access: `python build.py car <XX>` in `car/` makes the file for a USB stick.
3. On the phone: *Settings, Add a car, Show a code*. In the car: *Connect to my server*, then the server's address in numbers and the code.

**After each start of the head unit, open the VPN app and this one once.** The unit does not start them by itself.

Still to be found out in a car: whether the app goes on in the background, and for how long after locking. *Settings, How long it stays online* on the phone shows it after the first trips.

## The values of the car

The unit gives apps two blocks of numbers about the car, without names, and some settings. The app sends them as they are, and the server reads the ones that are known (`known` in `server/values.go`). On the phone, *Settings, Values from the car* lists those. Under *Raw numbers* is everything the car sends: change something in the car and see which number changes, then tap it and say what it is. That needs no new version of the app, and reports from before are read again too.

If the app ends while it asks for one of these blocks for the first time, it leaves that block out from then on.

## What to know about safety

- The server knows where your car is and was. Do not open its port to the internet; the VPN is the way in.
- Between the phone and the server there is plain HTTP inside the VPN or your home. For HTTPS put a reverse proxy in front of it.
- The car has a key of its own, which can only report and fetch a destination. *Remove* on the phone ends it, and deletes the car's trips.
- The key, and what waits to be sent, positions among it, are in the app's folder on the unit, where other homebrew apps can read them. Tap *Disconnect* before you sell the car.
- The app's log holds no address, key or position. The car's identification number is never read.

## Building and testing

    cd server && go test ./...
    cd car && pip install ziglang && python build.py all && python tests/test_service.py

More tests: `car/tests/test_screens.py` (PySide6), `car/tests/emulate.py` (unicorn, pefile: the unit's own ARM program) and `server/test_phone.py` (playwright). All of them use the real server, so `build.py` needs Go.

## Licences

- `server/`: MIT, [server/LICENSE](server/LICENSE). [Leaflet](https://leafletjs.com/) in it is BSD 2-Clause.
- `car/`: made from [Weather for Sensus](https://github.com/aaayd/SensusWeather) by aaayd, and under the same licence, PolyForm Noncommercial 1.0.0: [car/LICENSE.md](car/LICENSE.md), [car/THIRD-PARTY.md](car/THIRD-PARTY.md).

Volvo and Volvo On Call are trademarks of their owners.

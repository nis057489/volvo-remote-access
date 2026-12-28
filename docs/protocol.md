# What the car and the server say to each other

HTTP with JSON. The car always asks, and always through the proxy of the VPN app on the unit (`CONNECT` to `127.0.0.1:47150`).

## Pairing

`POST /api/car/pair` with `{"code":"12345678"}` gives `{"ok":true,"token":"...","name":"XC40"}`. A code is good for ten minutes, for one car, and is gone after five wrong tries (403).

## Reports

`POST /api/car/report` with `Authorization: Bearer <token>`:

    {"v":1,"app":"0.1.0-beta","now":1798480000,"items":[
      {"b":"1a2b3c4d","n":7,"t":1798479990,"k":"pos","lat":57700000,"lon":11900000}]}

- `b` is the run of the app and `n` counts up in it. The server keeps each pair once, so sending twice does no harm.
- `t` is when it was noted and `now` is when it is sent, both by the car's clock. If that clock is wrong, the server corrects `t` by the difference.
- An entry that makes no sense is passed over, as the car would otherwise send it for ever.
- 401: the car has been removed.

| `k` | | |
|---|---|---|
| `start` | `app` | the app has started, or was switched on |
| `pos` | `lat`, `lon` | millionths of a degree. After 25 m, or after a minute |
| `raw` | `live`, `more`, `set` | hex: 40 and 14 bytes from `QVICIFCarSignal`, 32 from `APS_UserDataSetting` (`car/view/signals.cpp`). When they change, at most every 5 s |
| `beat` | `view` | once a minute: the app lives; seconds since the screen's program last gave a sign |
| `dest` | `id`, `go` | what somebody in the car did with a destination |

The answer is `{"ok":true,"dest":null}`, or `dest` is `{"id":3,"name":"Beach","lat":...,"lon":...}` until the car has reported what became of it. The car starts no navigation by itself.

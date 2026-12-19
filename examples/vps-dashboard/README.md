# northstar · geats vps dashboard

a read-only Linux VPS overview built with a Geats HTTP backend and a vanilla HTML/CSS/JavaScript frontend. it displays load averages, memory, root filesystem usage, uptime, hostname, platform, and architecture.

## run

run the server from this directory so it can load `index.html`:

```sh
cd examples/vps-dashboard
geats server.gts
```

open `http://127.0.0.1:8080`. the JSON status endpoint is `http://127.0.0.1:8080/api/status`; `/healthz` returns `ok`.

to view a VPS dashboard from your workstation, keep the server bound to localhost and create an SSH tunnel:

```sh
ssh -L 8080:127.0.0.1:8080 user@your-vps
```

then open `http://127.0.0.1:8080` on your workstation. do not expose this sample directly to the public internet. it has no authentication and is intentionally limited to read-only metrics; it does not restart services, run browser-supplied commands, or modify the VPS.

the backend reads Linux `/proc` metrics and calls `hostname` and `df` without a shell. the page refreshes its status every five seconds.

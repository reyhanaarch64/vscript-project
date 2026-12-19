# northstar · geats vps dashboard

a read-only Linux VPS overview built with a Geats HTTP backend and a vanilla HTML/CSS/JavaScript frontend. it displays load averages, memory, root filesystem usage, uptime, hostname, platform, and architecture.

## run

run the server from this directory so it can load `index.html`:

```sh
cd examples/vps-dashboard
geats server.gts
```

the server listens on `0.0.0.0:8088`, so open `http://<your-vps-public-ip>:8088` from your workstation. the JSON status endpoint is `/api/status`; `/healthz` returns `ok`. allow TCP port 8088 in the VPS and cloud firewalls, preferably only from your own IP address.

this sample has no authentication. although it only exposes read-only metrics and does not restart services, run browser-supplied commands, or modify the VPS, its hostname and resource information will be visible to anyone who can reach the port. restrict firewall access and do not leave the port open to the public internet.

if you prefer not to expose a port, keep the server bound to localhost and create an SSH tunnel instead:

```sh
ssh -L 8088:127.0.0.1:8088 user@your-vps
```

then open `http://127.0.0.1:8088` on your workstation.

the backend reads Linux `/proc` metrics and calls `hostname` and `df` without a shell. the page refreshes its status every five seconds.

# Deployment

kameow-term listens on loopback only. To reach it from a phone, put it behind
an authenticating proxy. This guide uses Cloudflare Tunnel and Access.

## Behind Cloudflare Tunnel and Access

1. **First** create a self-hosted Access application for the hostname you will
   use (for example `term.example.com`) with an Allow policy for yourself only.
2. Then add a public hostname to your tunnel that points to
   `http://localhost:7681`.
3. Open the hostname on your phone. In Safari, *Share → Add to Home Screen*
   gives you a full-screen app.

Do it in this order. With the hostname published before the Access
application exists, anyone can reach your shell.

If you do not turn on Access verification (below), also tell kameow-term the
public hostname, or it refuses the requests with 403, and sign the phone in
once with the login token:

```sh
kameow-term -allowed-host term.example.com
kameow-term -allowed-host term.example.com -login-url   # prints https://term.example.com/login?token=…
```

## Verify the Access token (recommended)

With both flags set, every request must carry a valid Access JWT, so a request
that reaches the port without going through Access is refused with 403:

```sh
kameow-term -access-team myteam -access-aud <AUD tag>
```

- `myteam` is the name in `https://myteam.cloudflareaccess.com`.
- The AUD tag is shown in the Access application's settings in the Zero Trust
  dashboard.

kameow-term checks the signature (RS256, with keys fetched from the team's
certs endpoint and cached), the issuer, the audience and the validity period.
Access then is the sign-in, and no login token is used.

## Behind another proxy

Another HTTPS proxy works too. It must pass the `Host` header on, and set
`X-Forwarded-Proto` to the scheme the browser used, replacing whatever the
client sent. Cloudflare does both; `wss` for a WebSocket, as Traefik sends, is
fine. Without that header kameow-term cannot tell
that the browser came over HTTPS, and then does not refuse plain HTTP pages on
the same host name, mark the login cookie `Secure` or send HSTS.

HSTS makes a browser that has opened the host name over HTTPS refuse plain HTTP
for it, on every port, for a year. To reach the same machine over plain HTTP as
well, use its IP address or another name.

## On a local network

Without a proxy, kameow-term can listen on your LAN address. It then serves
plain HTTP: anyone who can watch the network sees the login token and the
terminal, so do this only on a network you trust. Limit who may connect with
`-allow-ip`, which takes IP addresses and ranges:

```sh
kameow-term -addr 0.0.0.0:7681 -allow-remote -allow-ip 192.168.1.0/24,10.0.0.5
```

- A connection from any other address gets 403 before anything else, even
  the sign-in page. The login token is still required.
- Only the address of the connection itself is checked. Headers such as
  `X-Forwarded-For` are set by the client and never let anyone in.
- Behind a proxy on the same machine (such as cloudflared) every connection
  comes from the proxy, so `-allow-ip` cannot tell clients apart there; use
  Access policies instead. On a loopback `-addr` a list without `127.0.0.1`
  refuses every connection; kameow-term warns about it.
- Without `-allow-ip`, any address that reaches the port may try to sign in.

## Running as a service

### systemd (Linux)

The unit is a template, `kameow-term@.service`: each instance runs as the
user it is named after. The `.deb` and `.rpm` packages install it and start
nothing. With the release archive, install it yourself (the archive's binary
went to `/usr/local/bin`):

```sh
sed 's#/usr/bin/kameow-term#/usr/local/bin/kameow-term#' kameow-term_*/systemd/kameow-term@.service \
  | sudo tee /etc/systemd/system/kameow-term@.service
sudo systemctl daemon-reload
```

Put your `-access-team` / `-access-aud` flags (or `-allowed-host`) in your
[flags file](usage.md#flags-file), then start your instance and get the
sign-in link:

```sh
sudo systemctl enable --now kameow-term@$USER
kameow-term -login-url
```

Stopping or restarting an instance ends every shell it started, including
programs started from them. Upgrading the package leaves running instances
on the old binary until you restart them; removing it stops them.

If several users run an instance on one machine, give each a different
`-addr` port in their flags file, and read the note on the login cookie in
[Security](../README.md#security): use Access verification or a hostname per
user.

### Homebrew services

There is no Homebrew tap yet, so `brew services` is not available. Once there
is one, the service will run without arguments: put your flags in the
[flags file](usage.md#flags-file) and restart the service after changing it.

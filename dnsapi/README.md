# acme.sh DNS hook for Nimisto

`dns_nimisto.sh` is the DNS-01 hook for [acme.sh](https://acme.sh). acme.sh does
not ship it, so copy it in by hand:

```bash
cp dnsapi/dns_nimisto.sh ~/.acme.sh/dnsapi/
```

Then issue a certificate the usual way:

```bash
export NIMISTO_Token="nim_your_api_token"
export NIMISTO_Api="https://api.dns.example.com/v1"

acme.sh --issue --dns dns_nimisto -d example.com -d '*.example.com'
```

Both are required. `NIMISTO_Api` is the API of your own panel. The token is
created there under **Account > API Keys** and needs the `zones.read`,
`records.read` and `records.write` permissions.

acme.sh saves both values on first use and reuses them on renewal, so a cron
renewal needs no environment of its own.

Report problems to [this repository](https://github.com/nimisto/cli/issues), not
to the acme.sh project.

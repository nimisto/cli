# Nimisto CLI

[![Latest release](https://img.shields.io/github/v/release/nimisto/cli?sort=semver&label=release)](https://github.com/nimisto/cli/releases)
[![License](https://img.shields.io/github/license/nimisto/cli)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/nimisto/cli)](go.mod)
[![Docker pulls](https://img.shields.io/docker/pulls/nimisto/cli)](https://hub.docker.com/r/nimisto/cli)

`nimisto` is the official command-line tool for [Nimisto](https://nimisto.org), an open-source, self-hosted panel for DNS zones with a REST API, DNSSEC, outbound event webhooks, and ISPmanager / DNSmanager API compatibility.

It is a single static binary that talks to the Nimisto REST API. It can create zones, edit records, import a BIND zone file, turn on DNSSEC and read back the DS records for your registrar, reconcile a whole account against a YAML file, and answer ACME DNS-01 challenges while a certificate is issued.

**Requirements**

A running Nimisto panel, an account on it and an API key, created in the panel under **Account > API Keys**. The administrator decides per user group which accounts may use the API, DNSSEC, webhooks and secondary (slave) zones.

The examples use a panel at `https://dns.example.com`; its API is then `https://api.dns.example.com/v1`. The CLI has no default address, so replace it with your own.

## Contents

- [Installation](#installation)
- [Quick start](#quick-start)
- [Command reference](#command-reference)
- [Zones](#zones) · [Records](#records) · [DNSSEC](#dnssec) · [Webhooks](#webhooks)
- [DNS-as-Code](#dns-as-code)
- [ACME / certificates](#acme--certificates)
- [Output formats and scripting](#output-formats-and-scripting)
- [Configuration](#configuration)
- [Migrating from another provider](#migrating-from-another-provider)
- [Troubleshooting](#troubleshooting)
- [Related projects](#related-projects)

## Installation

### Install script (Linux, macOS)

```bash
curl -sL https://get.dns.example.com/cli | sh
```

Your own panel serves the script on `get.` below its domain, once its administrator has mirrored a release there. The script detects your platform, downloads the matching archive from the same host, verifies it against the `checksums.txt` published beside it, and installs to `/usr/local/bin`.

`https://get.dns.example.com/cli/latest` names the version currently served, and `https://get.dns.example.com/cli/download/<version>/` holds the archives and their `checksums.txt`.

### Homebrew (macOS, Linux)

```bash
brew install --cask nimisto/tap/nimisto-cli
```

### Go install

Requires Go 1.26 or later.

```bash
go install github.com/nimisto/cli/cmd/nimisto@latest
```

### Prebuilt archive

Every release publishes `nimisto_<version>_<os>_<arch>.tar.gz` (`.zip` on Windows) plus a `checksums.txt`, on the [releases page](https://github.com/nimisto/cli/releases).

```bash
curl -LO https://github.com/nimisto/cli/releases/download/v1.0.0/nimisto_1.0.0_linux_amd64.tar.gz
tar -xzf nimisto_1.0.0_linux_amd64.tar.gz
sudo mv nimisto /usr/local/bin/
nimisto version
```

Builds are published for Linux (`amd64`, `arm64`, `386`), macOS (`amd64`, `arm64`) and Windows (`amd64`, `arm64`).

### Docker

The image is `nimisto/cli`, tagged `latest` and per release, for `linux/amd64` and `linux/arm64`. The binary is the entrypoint, so append the command you want.

```bash
docker run --rm \
  -e NIMISTO_API_URL=https://api.dns.example.com/v1 \
  -e NIMISTO_TOKEN=nim_exampletoken1234567890 \
  nimisto/cli zone list
```

### From source

```bash
git clone https://github.com/nimisto/cli && cd cli
make build          # -> bin/nimisto
```

### Shell completion

```bash
nimisto completion bash > /etc/bash_completion.d/nimisto
nimisto completion zsh  > "${fpath[1]}/_nimisto"
nimisto completion fish > ~/.config/fish/completions/nimisto.fish
```

`nimisto completion --help` covers PowerShell and per-shell loading.

## Quick start

```bash
# 1. Authenticate. The token is checked against your panel, then stored with its address.
nimisto auth token nim_exampletoken1234567890 --api-url https://api.dns.example.com/v1
# Token verified. Authenticated as you@example.com
# Token saved to /home/you/.nimisto/config.yaml
# API URL saved: https://api.dns.example.com/v1

# 2. Create a zone and look at what was provisioned.
nimisto zone add example.com
nimisto zone info example.com          # nameservers to delegate to, SOA, DNSSEC state

# 3. Add records.
nimisto record add example.com A     @      203.0.113.10 --ttl 300
nimisto record add example.com A     www    203.0.113.10
nimisto record add example.com AAAA  @      2001:db8::10
nimisto record add example.com MX    @      mail.example.com --priority 10
nimisto record add example.com TXT   @      "v=spf1 -all"
nimisto record add example.com CAA   @      letsencrypt.org --tag issue --flags 0

# 4. Sign the zone and hand the DS records to your registrar.
nimisto dnssec enable example.com
nimisto dnssec ds-records example.com

# 5. Confirm the world can see it.
nimisto zone check example.com
```

Update the NS records at your registrar to the nameservers `nimisto zone info` prints. Until you do, the zone is live on your nameservers but nothing is delegated to it.

## Command reference

Every command accepts the [global flags](#global-flags). `nimisto <group> --help` prints the group; `nimisto <group> <command> --help` prints the flags and examples for one command.

### Authentication and account

| Command | What it does |
| --- | --- |
| `nimisto auth token <TOKEN>` | Verify a token against the API in `--api-url` and save both to the config file |
| `nimisto auth status` | Show who you are authenticated as, the API URL, and where the token came from |
| `nimisto auth logout` | Remove the saved token from the config file |
| `nimisto account info` | Account details |
| `nimisto account api-keys` | List the API keys on the account |

API keys carry scopes: `zones.read`, `zones.write`, `records.read`, `records.write`, `webhooks.read`, `webhooks.write`. Give each automation only the scopes it needs: a pipeline that only writes records does not need `zones.write`. DNSSEC commands ride on the zone scopes: reading status needs `zones.read`, enabling or disabling needs `zones.write`.

### Zones

| Command | What it does |
| --- | --- |
| `nimisto zone list` | List zones. `--search`, `--page`, `--per-page`, `--all` to walk every page |
| `nimisto zone add <domain>` | Create a zone. `--type master\|slave`, `--master-ip`, `--ns-group` |
| `nimisto zone ensure <domain>` | Create it only if it does not exist (safe to re-run) |
| `nimisto zone info <domain>` | Nameservers, SOA, record count, DNSSEC state |
| `nimisto zone export <domain>` | Export as a BIND zone file. `--format bind\|json` |
| `nimisto zone import <domain> <file>` | Import a BIND zone file. `--replace`, `--dry-run` |
| `nimisto zone check <domain>` | Query public resolvers and report what they see |
| `nimisto zone move <domain> <ns-group>` | Move the zone to another nameserver group |
| `nimisto zone delete <domain>` | Delete the zone and its records. `--force` skips the prompt |

```bash
nimisto zone list --all --search example
nimisto zone add example.com --ns-group <slug>
nimisto zone export example.com > example.com.zone
```

Internationalized zones are shown in their native spelling rather than as `xn--` punycode.

**Importing.** `zone import` creates the zone if it is missing, skips records that already match, and reports apex NS records as skipped, since the panel manages the zone's nameservers. `--dry-run` prints the plan and changes nothing. `--replace` additionally deletes records that the file does not define, never touching the apex SOA or NS.

```bash
nimisto zone import example.com ./example.com.zone --dry-run
#   + A www 203.0.113.10 (TTL 300)
#   ~ 2 apex NS record(s) skipped: nameservers are managed by Nimisto
#   1 to add, 12 unchanged. Run without --dry-run to apply.
nimisto zone import example.com ./example.com.zone
```

**Checking propagation.** `zone check` asks four public resolvers (Google, Cloudflare, Quad9, OpenDNS) for the zone's NS records, and for the apex A and MX records when the zone has them. It exits non-zero if any check fails, so a migration pipeline can gate on it.

**Moving between nameserver groups.** The zone keeps answering throughout: the new group's nameservers are provisioned before the command returns, and the old ones keep serving while resolvers refresh. Update the delegation at your registrar afterwards to the nameservers `nimisto zone info` prints. The slug is checked against the groups available on your account, and the CLI lists them if it does not match.

```bash
nimisto zone move example.com <ns-group> --dry-run
nimisto zone move example.com <ns-group>
```

### Records

| Command | What it does |
| --- | --- |
| `nimisto record list <domain>` | List records. `--type`, `--name`, `--search` |
| `nimisto record add <domain> <type> <name> <content>` | Create a record |
| `nimisto record ensure <domain> <type> <name> <content>` | Create it only if an exact type + name + content match is missing |
| `nimisto record update <domain> <record-id>` | Change `--content`, `--record-name`, `--ttl` or `--priority` |
| `nimisto record delete <domain> <record-id>` | Delete a record. `--force` skips the prompt |

Supported types: **A, AAAA, CNAME, MX, TXT, NS, SRV, CAA, PTR, ALIAS, DNAME, DS, TLSA**.

Type-specific values are separate flags rather than hand-composed rdata:

```bash
nimisto record add example.com SRV _sip._tcp sip.example.com \
  --priority 10 --weight 60 --port 5060
nimisto record add example.com CAA @ letsencrypt.org --tag issue --flags 0
nimisto record add example.com TLSA _443._tcp \
  abc123def4567890abc123def4567890abc123def4567890abc123def4567890 \
  --usage 3 --selector 1 --matching-type 1
nimisto record add example.com DS child \
  4d1e2f3a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f6 \
  --keytag 12345 --algorithm 13 --digest-type 2
```

`--ttl` is only sent when you pass it. A TTL belongs to the whole rrset, so without the flag the existing TTL is kept.

`record ensure` is the idempotent form: it creates the record unless an exact type + name + content match exists, and leaves the other values of a round-robin set alone.

```bash
# Safe to run on every deploy
nimisto record ensure example.com A app 203.0.113.20
nimisto record ensure example.com A app 203.0.113.21
```

### DNSSEC

| Command | What it does |
| --- | --- |
| `nimisto dnssec status <domain>` | Whether the zone is signed, and its key material |
| `nimisto dnssec enable <domain>` | Sign the zone and print the DS records to publish |
| `nimisto dnssec ds-records <domain>` | Print the DS records again, in any output format |
| `nimisto dnssec disable <domain>` | Unsign the zone. `--force` skips the prompt |

Keys are generated and the zone is signed on your nameservers; nothing is installed locally. Publish the DS records at your registrar to complete the chain of trust.

```bash
nimisto dnssec enable example.com
# DNSSEC enabled for example.com
#
# DS Records (add these at your registrar):
#   <one line per DS record, ready to paste>


# Machine-readable, for a registrar API
nimisto dnssec ds-records example.com --output json
```

Remove the DS records at the registrar and wait for the old ones to expire from resolver caches **before** running `dnssec disable`, or resolvers that still have the DS cached will treat the now-unsigned zone as broken.

### Webhooks

Subscribe one of your endpoints to the events your zones emit. The signing secret is printed once, on creation, and is what your receiver uses to verify each delivery.

| Command | What it does |
| --- | --- |
| `nimisto webhook list` | List the subscriptions on the account |
| `nimisto webhook show <webhook-id>` | One subscription plus its recent delivery attempts |
| `nimisto webhook create <url>` | Subscribe an endpoint. `--events` (required), `--description` |
| `nimisto webhook update <webhook-id>` | Change `--url`, `--events`, `--description` or `--active` |
| `nimisto webhook test <webhook-id>` | Queue a test event for delivery |
| `nimisto webhook delete <webhook-id>` | Remove the subscription. `--force` skips the prompt |

```bash
nimisto webhook create https://example.com/hooks/dns \
  --events zone.created,zone.deleted,record.created \
  --description "production"
# Webhook created (ID: xK9mPq2R)
# Signing secret: whk_ExampleSigningSecretNotARealOne1234567890
# Store the secret now; it is not shown again.

# Queue a test event, then read the delivery attempts back
nimisto webhook test xK9mPq2R
nimisto webhook show xK9mPq2R

# Pause deliveries without deleting the endpoint
nimisto webhook update xK9mPq2R --active=false
```

Event types:

| | | |
| --- | --- | --- |
| `zone.created` | `zone.updated` | `zone.deleted` |
| `record.created` | `record.updated` | `record.deleted` |
| `dnssec.enabled` | `dnssec.disabled` | |
| `zone.health.problem` | `zone.health.resolved` | |

`webhook test` queues the event; `webhook show` reports the delivery result. Requires an API key with the `webhooks.read` / `webhooks.write` scopes.

## DNS-as-Code

Declare zones in YAML, keep the file in git, and let CI reconcile the account against it. `nimisto apply` is a dry run by default and only writes with `--confirm`.

```yaml
# nimisto.yaml
zones:
  example.com:
    dnssec: true
    records:
      - { type: A,     name: "@",      content: "203.0.113.10", ttl: 300 }
      - { type: A,     name: www,      content: "203.0.113.10" }
      - { type: AAAA,  name: "@",      content: "2001:db8::10" }
      - { type: CNAME, name: api,      content: "example.com" }
      - { type: MX,    name: "@",      content: "mail.example.com", priority: 10 }
      - { type: TXT,   name: "@",      content: "v=spf1 include:_spf.example.com -all" }
      - { type: TXT,   name: _dmarc,   content: "v=DMARC1; p=reject; rua=mailto:dmarc@example.com" }
      - { type: SRV,   name: _sip._tcp, content: "sip.example.com", priority: 10, weight: 60, port: 5060 }
      - { type: CAA,   name: "@",      content: "letsencrypt.org", tag: issue, flags: 0 }
```

```bash
nimisto diff                    # what would change
nimisto apply                   # the same: apply is a dry run until --confirm
nimisto apply --confirm         # write it
nimisto apply --confirm --delete  # also remove records the file does not define
nimisto apply --confirm --zone example.com   # one zone out of a multi-zone file
nimisto pull example.com > nimisto.yaml       # generate the file from what is live
```

| Flag | Applies to | Meaning |
| --- | --- | --- |
| `--file` | `apply`, `diff`, `pull` | Config file path (`apply` and `diff` default to `nimisto.yaml`) |
| `--confirm` | `apply` | Actually write the changes |
| `--zone` | `apply`, `diff` | Restrict to one zone defined in the file |
| `--delete` | `apply`, `diff` | Remove remote records the file does not define |
| `--append` | `pull` | Append to `--file` instead of overwriting |

**Notes**

- A zone named in the file but absent on the account is **created** by `apply --confirm`. `dnssec: true` enables signing on a zone that is not yet signed; it is not turned off by setting it back to `false`.
- `pull` omits the apex SOA and NS records, which are managed for you, so `pull` followed by `apply` changes nothing.
- `--zone` naming a zone the file does not define is an error.
- `${VAR}` references are substituted from the environment; a variable with no value is an error.
- `apply --confirm` exits non-zero if any operation failed, after attempting them all and printing which ones failed.

```yaml
# Same file, different environments
zones:
  ${DOMAIN}:
    records:
      - { type: A, name: "@",   content: "${SERVER_IP}" }
      - { type: A, name: www,   content: "${SERVER_IP}" }
```

```yaml
# .github/workflows/dns.yml
- name: Plan
  run: nimisto diff
  env:
    NIMISTO_API_URL: https://api.dns.example.com/v1
    NIMISTO_TOKEN: ${{ secrets.NIMISTO_TOKEN }}

- name: Apply
  if: github.ref == 'refs/heads/main'
  run: nimisto apply --confirm
  env:
    NIMISTO_API_URL: https://api.dns.example.com/v1
    NIMISTO_TOKEN: ${{ secrets.NIMISTO_TOKEN }}
```

## ACME / certificates

`nimisto acme hook` writes and removes the `_acme-challenge` TXT record for a DNS-01 challenge. It finds the right zone by walking up from the name being validated, so a challenge for `sub.example.com` lands in the `example.com` zone as `_acme-challenge.sub`.

It reads `CERTBOT_DOMAIN` and `CERTBOT_VALIDATION` from the environment, which is exactly what certbot's manual hooks set:

```bash
certbot certonly --manual \
  --preferred-challenges dns \
  --manual-auth-hook "nimisto acme hook --action create" \
  --manual-cleanup-hook "nimisto acme hook --action delete" \
  -d '*.example.com' -d example.com
```

Or drive it directly, from any ACME client that can shell out:

```bash
nimisto acme hook --action create --domain example.com --validation "<value>"
nimisto acme hook --action delete --domain example.com --validation "<value>"
```

For certbot there is also a native plugin that needs no shell hooks: [certbot-dns-nimisto](https://github.com/nimisto/certbot-dns-nimisto). For acme.sh, use the hook in [`dnsapi/`](https://github.com/nimisto/cli/tree/main/dnsapi).

Give the key this runs with `zones.read`, `records.read` and `records.write` only.

## Output formats and scripting

Commands that return data honour `--output` / `-o`: `table` (the default), `json`, `yaml`, `csv`. That covers `zone list`, `zone info`, `zone move`, `record list`, `dnssec status`, `dnssec ds-records`, `account info`, `account api-keys`, `webhook list`, `webhook show` and `webhook update`. The commands that report progress (`apply`, `zone import`, `zone check`, `record add`) print plain text, and `zone export` prints the zone file itself.

```bash
nimisto zone list --all -o json | jq -r '.[].name'
nimisto record list example.com -o csv > records.csv
nimisto zone info example.com -o yaml
```

**Exit codes**

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | The operation failed: API error, network failure, a failed propagation check |
| `2` | Usage error: unknown command or flag, wrong number of arguments |

A misspelled subcommand also exits with `2`.

```bash
# Bulk-retime every A record in a zone
nimisto record list example.com -o json \
  | jq -r '.[] | select(.type == "A") | .id' \
  | xargs -I{} nimisto record update example.com {} --ttl 300

# Gate a deploy on the zone actually resolving
if ! nimisto zone check example.com; then
  echo "DNS not propagated yet" >&2
  exit 1
fi

# Report every zone that is not signed
nimisto zone list --all -o json | jq -r '.[].name' | while read -r zone; do
  nimisto dnssec status "$zone" -o json | jq -e '.enabled' >/dev/null || echo "unsigned: $zone"
done
```

`--quiet` suppresses non-essential output, and colour follows `--color auto|always|never` and the [`NO_COLOR`](https://no-color.org) convention.

## Configuration

Settings resolve in increasing priority: built-in default, config file, environment variable, explicitly set flag.

### Environment variables

| Variable | Purpose |
| --- | --- |
| `NIMISTO_TOKEN` | API token. The usual choice in CI |
| `NIMISTO_API_URL` | API base URL of your panel, `https://api.<panel domain>/v1` |
| `NIMISTO_CONFIG` | Config file path |
| `NIMISTO_TIMEOUT` | HTTP timeout in seconds |
| `NO_COLOR` | Disables colour when set to any value |
| `HTTPS_PROXY`, `HTTP_PROXY` | Honoured by Go's HTTP client, no extra configuration |

### Config file

`~/.nimisto/config.yaml`, written with owner-only permissions because it holds the token. `nimisto auth token` creates it; `nimisto config` edits it.

```bash
nimisto config view                    # resolved settings, token masked
nimisto config set output json         # keys: api-url, token, output, color, timeout
nimisto config get api-url
```

```yaml
# ~/.nimisto/config.yaml
api_url: https://api.dns.example.com/v1
token: nim_exampletoken1234567890
output: table
color: auto
timeout: 30
```

### Global flags

| Flag | Default | Description |
| --- | --- | --- |
| `--token` | (none) | API token, overriding config file and environment |
| `--api-url` | (none) | API base URL of your panel. Required, here or in the environment or config file |
| `--config` | (none) | Config file path (default `~/.nimisto/config.yaml`) |
| `--output`, `-o` | `table` | Output format: `table`, `json`, `yaml`, `csv` |
| `--color` | `auto` | Colour mode: `auto`, `always`, `never` |
| `--quiet`, `-q` | `false` | Suppress non-essential output |
| `--verbose`, `-v` | `false` | Print each HTTP request, its status, and the rate-limit budget |
| `--dry-run` | `false` | Preview the change without applying it |
| `--timeout` | `30` | HTTP timeout in seconds |

`--dry-run` previews without writing on `zone add`, `zone ensure`, `zone delete`, `zone move`, `zone import`, `record add`, `record ensure`, `record update`, `record delete`, `dnssec enable`, `dnssec disable`, and every `webhook` command that changes something. `apply` has its own form of this: it is a dry run until you pass `--confirm`.

## Migrating from another provider

To migrate from any provider that speaks BIND zone-file format (Route 53, Cloudflare, DNSmanager, PowerDNS, BIND, NSD), export the zone file, import it, verify, then repoint the delegation.

```bash
# 1. Import, with a dry run first
nimisto zone import example.com ./example.com.zone --dry-run
nimisto zone import example.com ./example.com.zone

# 2. Compare against the old provider's answers, then look at the delegation
nimisto record list example.com
nimisto zone info example.com          # the nameservers to set at your registrar

# 3. After repointing, confirm public resolvers agree
nimisto zone check example.com
```

**Getting the zone file out**

| Leaving | How |
| --- | --- |
| Cloudflare | Export the zone file from the dashboard's DNS section |
| AWS Route 53 | `cli53 export example.com > example.com.zone` |
| ISPmanager / DNSmanager | Export the domain as a zone file, or point the software at the panel's ISPmanager-compatible API instead |
| A self-hosted nameserver | The zone files you already have |

**Keeping the old provider live while you cut over.** Create the zone as a secondary and let it transfer from your existing primary, so your new nameservers answer identically to the ones you are leaving before you repoint the delegation:

```bash
nimisto zone add example.com --type slave --master-ip 203.0.113.53
```

**Lowering TTLs first.** A day before the cutover, drop the TTL on the records that matter so resolvers pick up the change quickly:

```bash
nimisto record list example.com -o json \
  | jq -r '.[] | select(.type == "A" or .type == "MX") | .id' \
  | xargs -I{} nimisto record update example.com {} --ttl 300
```

## Troubleshooting

**`not authenticated. Run nimisto auth token <TOKEN> --api-url <URL> to authenticate`**
No token was found in the flag, the environment, or the config file. `nimisto auth status` reports which of the three a token is coming from when there is one.

**`the API URL is not set`**
The CLI does not know which panel to talk to. Pass `--api-url`, set `NIMISTO_API_URL`, or save it with `nimisto config set api-url https://api.dns.example.com/v1`.

**`invalid token format: must start with 'nim_' prefix`**
That is not an API key. Create one in your panel under **Account > API Keys**.

**`token validation failed`**
The token was rejected by the API it was sent to. Check `nimisto auth status` for the API URL in effect, and that the key has not been revoked or expired.

**`zone "example.com" not found`**
The zone is not on this account, or the key lacks `zones.read`. `nimisto zone list --all --search example` shows what the key can actually see.

**A 403 on a command that used to work**
The key is missing a scope. Writes need `zones.write` / `records.write`; webhooks need their own pair. `nimisto account api-keys` lists the keys and what each one carries.

**Rate limiting on a bulk import**
The client reads the rate-limit headers and waits for a short window to reset, so a large import slows down instead of failing. A longer limit is reported with the time left.

**Transient network or 5xx failures**
Read requests are retried, up to three attempts in total, with exponential backoff and jitter. Writes are not retried, since a failed write may already have been applied; the error is reported instead.

**Seeing what is actually on the wire**
`--verbose` prints each request, its status, the duration, and the rate-limit headers.

```bash
nimisto zone list --verbose
```

**Corporate proxy**
Set `HTTPS_PROXY` / `HTTP_PROXY`; Go's HTTP client picks them up with no further configuration.

**Windows**
Download the `windows` archive from the [releases page](https://github.com/nimisto/cli/releases), or `go install`. Everything in this README works the same, with `%USERPROFILE%\.nimisto\config.yaml` as the config path.

## Related projects

| Project | Use it when |
| --- | --- |
| [Terraform provider](https://github.com/nimisto/terraform-provider-nimisto) | DNS is part of a larger infrastructure state you already manage in Terraform |
| [OctoDNS provider](https://github.com/nimisto/octodns-nimisto) | You manage several DNS providers at once and want one YAML source for all of them |
| [Certbot plugin](https://github.com/nimisto/certbot-dns-nimisto) | Certbot issues your certificates and you want a native DNS-01 plugin instead of shell hooks |
| [Homebrew tap](https://github.com/nimisto/homebrew-tap) | Installing and updating the CLI on macOS or Linux |

For DNS-as-Code without Terraform, `nimisto apply` needs no state file.

## Links

- **Website and documentation**: [nimisto.org](https://nimisto.org)
- **Issues and feature requests**: [GitHub Issues](https://github.com/nimisto/cli/issues)
- **Changelog**: [CHANGELOG.md](CHANGELOG.md)

Report security issues through [a private advisory](https://github.com/nimisto/cli/security/advisories/new), not in a public issue.

## License

[Apache-2.0](LICENSE)

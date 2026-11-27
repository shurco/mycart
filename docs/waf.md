# Web application firewall (WAF)

myCart ships with [Coraza](https://coraza.io) and the
[OWASP Core Rule Set](https://coreruleset.org) (CRS) built into the binary. There is
nothing to install; both the latest CRS and the LTS line are included and updated with
myCart itself.

Open **Settings → Firewall (WAF)** in the admin panel.

## Defaults

- A **new** installation starts with the WAF on, in **Detection only** mode: attacks are
  logged and nothing is blocked. Existing installations keep the WAF off until you enable it.
- Paranoia level 1 (fewest false positives).
- Coraza's recommended configuration is always loaded first.

Switch to **Block attacks** only after you have watched the log for false positives. Product
descriptions and page editors submit HTML and are the usual source of them.

## Logs

WAF events are written to **stderr** as one JSON object per line, next to the access log
(`SecAuditLog /dev/stderr`). Request bodies are not logged.

## Rules file

The **Rules file** tab edits `lc_base/waf/custom.conf`, loaded after the CRS setup and
before the CRS rules, which is where exclusions belong. The file is compiled against the
current settings before it is saved; if it is rejected, nothing changes and the error is
shown. `SecRuleEngine`, `SecAuditLog*`, `SecDebugLog`, `SecDataDir`, `SecTmpDir`,
`SecUploadDir`, `SecRuleScript`, the `exec` action and `Include` of anything but a built-in
`@` bundle are refused.

Nothing is exempted by default, payment callbacks included. If a provider's callback is
blocked, add an exclusion, for example:

```
SecRule REQUEST_URI "@beginsWith /cart/payment/callback" \
    "id:1100001,phase:1,pass,nolog,ctl:ruleEngine=Off"
```

Saving the rules file itself (`PUT /api/_/settings/waf/config`) is never inspected.

## IP blocklist and whitelist

The **Blocklist** and **Whitelist** tabs take URLs of plain-text lists, one IP address or CIDR
range per line (`#` and `;` comments are fine).

- The **whitelist wins**: a request from a whitelisted address skips the blocklist and the
  CRS entirely.
- A URL is downloaded when you add it, then again on the refresh interval (default 24 h), or
  with **Refresh now**. Download and rebuild are separate: a failed download keeps the previous
  file and shows the error; the WAF reloads only when the merged list changes.
- Lists must be public: addresses on loopback, private and link-local ranges are refused, and
  so is a list with no valid entry or a `/0` range.
- Adding a blocklist that contains your own address is refused unless the whitelist covers it.

The client address is the one Fiber reports. Behind a reverse proxy, make sure it forwards the
real address, or the WAF sees the proxy's.

## Recovery

If a rule locks you out of the panel, start myCart with `MYCART_WAF=off` to keep the WAF off
whatever the settings say, then fix the rules. A rule set that fails to load at startup is
logged and the shop starts without the WAF.

## Files

`lc_base/waf/` holds `main.conf` (generated, overwritten), `custom.conf`, `lists/allow.txt`,
`lists/block.txt` (merged) and `lists/src/<kind>/<id>.txt` (one per URL).

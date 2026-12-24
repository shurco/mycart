# Coraza WAF integration plan

Status: implemented (see docs/waf.md). Manual IP entries (single IPs typed into the UI) were not built; lists are URL-only.

## Decisions
- Go bumped to 1.27 (go.mod, CI, Dockerfile); use `github.com/gofiber/contrib/v3/coraza` v0.3.2.
- Logging: `SecAuditEngine RelevantOnly`, `SecAuditLogFormat JSON`, `SecAuditLog /dev/stderr`
  (same stream as the zerolog access log). No in-house middleware.
- New installs: WAF enabled in `DetectionOnly`; upgrades: disabled. Paranoia level 1.
- No default path exemptions (payment callbacks inspected). Exemptions are configured by the
  admin in `custom.conf` / a `waf` setting. Only hard-coded exemption: the WAF config-save
  endpoint (`PUT /api/_/settings/waf/config`), so rule text cannot lock the admin out.

## Backend: `internal/waf`
- Manager owns coraza Engine, `lc_base/waf/`, reload mutex.
- RootFS = mergefs(crs.FS, lts.FS, plugins.FS, corazaconf.FS, os.DirFS("lc_base/waf")).
- Load order: `@coraza.conf-recommended` -> generated engine/audit/paranoia directives ->
  `generated.conf` (allow rule id 1000 `ctl:ruleEngine=Off`, block rule id 1001) ->
  crs-setup (latest or lts) -> `custom.conf` -> `@owasp_crs/*.conf` or `@owasp_crs_lts/*.conf`
  (v4.25.2; mutually exclusive, setting `crs_flavour`).
- Files: `custom.conf` (editable), `generated.conf` (read-only), `lists/{allow,block}.txt`
  (merged), `lists/src/<kind>/<sha>.txt` (one per URL).
- IP lists: fetch (pkg/httpclient, size cap, SSRF guard incl. redirects, line validation via
  netip, atomic write) is separate from compile (merge/dedupe, reload only on change).
  Scheduler (default 24h, min 1h) + manual refresh. Failed fetch keeps old file.
- Whitelist wins: allow rule runs first; add `!@ipMatchFromFile allow` to block rule if spike
  shows `ctl:ruleEngine=Off` does not skip later rules.

## API (register before `/:setting_key`)
- GET/PATCH `/api/_/settings/waf` (registry group `waf`; PATCH reloads)
- GET/PUT `/api/_/settings/waf/config` (trial compile -> atomic write -> reload; 422 on error)
- GET `/api/_/settings/waf/iplists`; POST `/iplists/:kind`, DELETE `/iplists/:kind/:id` (allow|block); POST `/iplists/refresh`
- GET `/api/_/settings/waf/status`
- List URLs + status stored as JSON under key `waf_iplists` (GroupFieldMap has no slice type).

## Admin UI
`web/admin/src/routes/settings/waf/+page.svelte`, tabs: General / Config file / Blocklist /
Whitelist; nav entry in `Main.svelte`; i18n in all locales.

## Safeguards
- Reject blocklist containing requester IP; env/CLI `MYCART_WAF=off` recovery switch.
- Failed startup config -> log + WAF disabled, never refuse to boot.
- Reject dangerous directives in custom.conf (SecAuditLog != /dev/stderr, exec, Include outside root).
- Audit log parts exclude bodies (`SecAuditLogParts ABIJDEFHZ`).

## Steps
1. Spike: go 1.27 bump + deps; verify ipMatchFromFile relative path on merged FS, ctl precedence,
   /dev/stderr audit output, Reload.
2. internal/waf + tests. 3. IP list downloader + tests (httptest). 4. Settings model/registry/
handlers/routes + tests. 5. app.go wiring + tests. 6. Admin UI. 7. Docs/AGENTS.md/CI.
8. Verify: build, vet, test -race (sqlite + postgres), bun build, manual SQLi probe.

# Flows (flow designer)

Recurring changes on many servers – swapping an image in Compose files, changing a port from
`8000` to `80`, writing a version from an API into a `.env` – are built as a **flow** of blocks
connected by lines. The agent itself runs it (no `sed`, `bash` or extra tools), with a
**preview**, **backups** and **rollback**.

![Flow designer with blocks and connections](../screenshots/flows-editor.png){ .shadow }

## Editor

Under **Flows** create a new flow or start **from a template**. Blocks are on the left, the canvas
in the middle, the properties of the selected block on the right. Every block has an input at the
top and two outputs at the bottom:

- **ok** (green) – continue when the block succeeded,
- **Error** (red) – branch for the failure case, e.g. to *Roll back*.

A flow has exactly one start block (no incoming line) and must not contain cycles. If a block's
error output is **not connected**, the flow stops there and **automatically** restores every file
changed so far.

**Parameters** (e.g. `FROM`, `TO`) are asked by the wizard before starting; inside the flow they
are `{{param.FROM}}`.

## Blocks

| Block | What it does | In the preview |
|---|---|---|
| **Find files** | Paths/globs (one per line, optional "contains …") **or** the Compose files of all containers with an image (via the Compose labels; the name is enough, e.g. `php-fpm-prod` for `registry…/docker/php-fpm-prod`, `*` as wildcard; no tag = all tags; plus the `.env` if the image is there). Its own backups (`*.roster-bak-*`) are never matched. No matches = device not affected, the flow ends without error. | runs |
| **Replace text** | Literal or regular expression (`$1` …), optionally only in lines containing a text (e.g. `image:`). A backup `<file>.roster-bak-<run>` is written per file first. Without matches the flow ends here without error (device already switched), unless "Continue even if nothing was replaced" is set. | shows the diff, changes nothing |
| **Read value** | Reads a value from YAML/JSON (path like `services.php-fpm.image`, `"a.b"` for dots in names, number = list index) or a key from a `.env`. *Part* extracts the tag (`…:2.4.0` → `2.4.0`, no tag `latest`) or the repository from an image reference. Result: `{{steps.ID.value}}`. | runs |
| **Edit YAML** | Edits YAML precisely, comments, quotes and indentation stay: `set path = value`, `append path = item` (only if new), `ensure path = value` (only if missing), `delete path [= list item]`. Missing parts are created. `{a,b,c}` in the path applies to several entries, `{{value.repo}}`/`{{value.tag}}`/`{{value.suffix}}`/`{{value}}` in the value stand for the current value (`suffix` = a variant like `_tp` from `2.4.0_tp`). Backup and diff as with *Replace text*; without changes the flow ends. | shows the diff |
| **.env file** | Creates a `.env` or maintains keys in it; comments, order and other keys stay. *Set* always writes, *Only if missing* only when the key is missing or empty — for generated secrets that should stay the same on the next run —, *Remove* deletes keys. A relative path (default `.env`) sits next to the previous block's files, i.e. per Compose project; the flow then continues with the same projects. Values with `$`, spaces and the like are quoted so compose reads them unchanged. New files get `0600`. Backup, diff and rollback as with *Replace text*. | shows the diff, secrets as `••••` |
| **Docker Compose** | `pull`, `up -d`, `restart`, `down` – for the projects found (affected services only) or a directory; `docker compose` with fallback to `docker-compose`. | shows the commands |
| **Command / script** | Own command or a library script; exit ≠ 0 = failure. | not executed |
| **Query API** | HTTP request with headers/body; a JSON path yields a value (`{{steps.api.value}}`). | GET/HEAD only |
| **Check** | Container running (without a name: the affected Compose services), HTTP status, TCP port, file contains text, compare value – also as a version (`2.10.0 > 2.9.1`, `v` prefix ignored, `-rc` lower than the final release, suffixes like `_tp` are ignored) – with retries. *Not met: end the flow without error* turns it into a condition ("otherwise do nothing"). | comparisons and "file contains" run, the rest is skipped |
| **Filesystem** | `mkdir path [mode=0775] [owner=33:33]`, `chmod path 0775`, `chown path user:group`, `file path = "content"` – each only when needed. Rollback removes newly created (empty) directories and files and restores permissions/owner. | shows the planned steps |
| **Command in container** | `docker exec` in a Compose service (in the project of the previous *Find files*) or container, optional user/working directory – e.g. `bin/console cache:clear`. | shows command and container |
| **Back up database** | dump from MySQL/MariaDB, MongoDB or PostgreSQL (credentials from the container environment), gzip-compressed to `/var/backups/roster`, the newest *N* are kept. Path as `{{steps.ID.value}}`. Kept on rollback. | checks that the dump tool exists |
| **Clean up Docker** | removes dangling or all unused images (older than *N* days). Cannot be undone. | lists what would be removed |
| **Notify** | message via the alert channels (also during maintenance windows), placeholders allowed. | sends nothing |
| **Roll back** | Undoes all changes of this run (files, directories, permissions), optionally followed by `up -d` for the whole Compose project. | skipped |
| **Wait** | Waits up to 10 minutes. | skipped |

**Try it out:** For the *Edit YAML* block, *Try it out …* opens a three-column window: on the left a
pasted YAML file (e.g. your Compose file) and values for the parameters, in the middle the
operations (changes go straight into the block), on the right the preview as diff or full result –
with a message per operation. It uses the same code as the agent; nothing is saved or executed.

**Only run if …:** Every block has this optional field. If it contains e.g. `{{param.DB_SERVICE}}` and the parameter is empty, the block is skipped and the flow continues via *ok*; with `!` in front it only runs when the value is empty. This lets parameters switch steps on and off.

**Placeholders:** `{{param.NAME}}`, `{{steps.ID.value}}`, `{{steps.ID.out}}` (command output),
`{{steps.ID.json.path.0.field}}`, `{{steps.ID.files}}` and the device fields `{{agent.field}}`,
`{{client.field}}`, `{{site.field}}`.

**Generators:** In every block `{{random}}`/`{{random:24}}` (letters and digits, default 32),
`{{random_hex:64}}`, `{{random_base64:32}}` (N random bytes, e.g. Laravel
`APP_KEY=base64:{{random_base64:32}}`) and `{{uuid}}` produce random values; `{{sha256:text}}`,
`{{sha1:text}}`, `{{md5:text}}` and `{{base64:text}}` convert, `{{bcrypt:password}}` and
`{{htpasswd:user:password}}` (basic auth for Traefik/nginx) hash. Placeholders can be nested:
`{{bcrypt:{{param.ADMIN_PASSWORD}}}}`. Generated values are not stored in the result; in the `.env`
preview they — like every key containing PASSWORD, SECRET, KEY, TOKEN … — are shown as `••••`.
In other blocks (e.g. *Replace text*) the diff shows the value.

## Running: preview → test server → rollout

![Wizard with preview and diff](../screenshots/flows-run.png){ .shadow }

1. Choose **parameters and a preview server**, *Start preview*: that server's agent runs the flow as
   a dry run and shows per block what would happen – including the diff of every file.
2. **Run on test server**: the same server, this time for real (with backups).
3. **Roll out** to a company, a site, a tag, all devices or – from the Containers tab – the affected
   devices. The table shows the state per device; devices without matches appear as *not affected*.

**Staged rollout.** *Concurrently* limits how many devices run the flow at the same time (all,
1 = one after another, 3, 5, 10) – so that, say, 50 servers do not pull images from your own
registry all at once. The remaining devices show as *waiting* in the table; as soon as a device
reports its result, the next one starts (alphabetically by hostname). A device that reports
nothing for 30 minutes (offline) frees its slot; the command stays queued for it. With **Stop on
failure** no further device starts after a failed or rolled-back one – the wizard shows *Halted*
with **Continue anyway**. **Cancel waiting** drops the devices not yet started; running ones
finish normally. The rollout continues server-side even with the browser closed.

**Flows → Runs** lists earlier runs with their results; single runs can be deleted. **Copy** (in the
list or in the editor) creates a flow as the starting point for a variant – in the editor including
unsaved changes.

## Sharing flows (JSON)

Flows can be shared as a file in the **roster-flow** exchange format (version 1): **Export** in the
list or in the editor downloads `<name>.roster-flow.json`, **Import** in the list accepts such a file
(upload or paste), validates it (*Check* changes nothing) and creates a new flow – one with the same
name stays unchanged and the import is called "Name (Import)".

- **Library scripts** are embedded on export (`script` + `shell`) because their IDs do not exist on
  other servers; a document with `script_id` is rejected on import.
- **Positions** (`x`, `y`) are optional; without them the editor stacks the blocks vertically.
- The **JSON Schema** is at
  [roster-rmm.dev/schemas/roster-flow-1.schema.json](https://roster-rmm.dev/schemas/roster-flow-1.schema.json).
  With `"$schema"` in the file, editors like VS Code validate and complete blocks and settings while
  you type.
- Via API: `GET /api/v1/flows/{id}/export`, `POST /api/v1/flows/import` (with `?dry_run=1` to only
  validate).

```json
{
  "$schema": "https://roster-rmm.dev/schemas/roster-flow-1.schema.json",
  "format": "roster-flow",
  "version": 1,
  "name": "Switch port 8000 to 80",
  "params": [{ "name": "DIR", "label": "Compose directory", "required": true }],
  "nodes": [
    { "id": "find", "type": "find_files", "config": { "mode": "paths", "paths": "{{param.DIR}}/docker-compose.yml" } },
    { "id": "repl", "type": "replace", "config": { "search": "\"8000:8000\"", "replace": "\"80:8000\"" } },
    { "id": "up", "type": "compose", "config": { "action": "up", "all_services": true } },
    { "id": "rb", "type": "rollback", "config": { "compose_up": true } }
  ],
  "edges": [
    { "from": "find", "port": "ok", "to": "repl" },
    { "from": "repl", "port": "ok", "to": "up" },
    { "from": "up", "port": "fail", "to": "rb" }
  ]
}
```

## Templates

- **Compose: raise version if older** – reads the image tag of a service (e.g. `php-fpm`), checks "older than 2.5.0" and then: back up the database (parameter `DB_SERVICE`, empty = no), create the volume directory (`VOLUME_DIR`, empty = plain Docker volume), raise the images of `web`, `php-fpm`, `cron` to 2.5.0 (repository and `_tp` stay), add mount and volume, `pull`, `up -d`, check, run a command in the container (`POST_CMD`, e.g. `bin/console cache:clear`), clean up dangling images, report success. On failure: undo everything, restart the whole project, report the failure – the database backup stays. Otherwise *not affected*. The core is this *Edit YAML* block:

    ```
    set    services.{web,php-fpm,cron}.image = {{value.repo}}:2.5.0{{value.suffix}}
    append services.{php-fpm,cron}.volumes = shop_media:/var/www/media
    ensure volumes.shop_media = {}
    ```

    `{{value.suffix}}` keeps variants like `_tp`: `2.4.0_tp` becomes `2.5.0_tp`.

    A short-form value (`{…}` or `[…]`) is written as a block when created – so a volume with driver
    options fits on one line:

    ```
    ensure volumes.shop_media = {driver: local, driver_opts: {type: none, o: bind, device: /data/volumes/shop_media}}
    ```

    becomes

    ```yaml
    volumes:
      shop_media:
        driver: local
        driver_opts:
          type: none
          o: bind
          device: /data/volumes/shop_media
    ```

- **Replace image in Compose** – find Compose files with the old image, replace it in the `image:`
  line, `pull`, `up -d`, wait briefly, check; on failure roll back and bring the previous state up.
  Under **Security → Containers**, *Replace image …* opens this template with the image and the
  affected devices prefilled (e.g. `jrcs/letsencrypt-nginx-proxy-companion` →
  `nginxproxy/acme-companion`).
- **Replace value in file and restart services** – e.g. port `8000` → `80`, restart the project,
  check the port.
- **Query API and write value** – read a value by JSON path and write it into a file via regular
  expression.

!!! note "Permissions"
    Editing flows requires the *Script library* permission, running them *Operate devices*. Every
    start is in the audit log. The agent runs flows with its own privileges (root or SYSTEM) –
    backups stay next to the files.

# Monitor requests

An HTTP monitor calls its URL once a minute. By default that is a plain `GET`. The monitor form also lets you choose the method and add headers and a body, for endpoints that need a token or a JSON `POST`. Two optional settings check the answer itself: its [content](#check-the-content) and its [response time](#response-time-limit).

## Method
`GET` (default), `HEAD`, `POST`, `PUT`, `PATCH` and `DELETE`. Nothing else.

`POST`, `PUT`, `PATCH` and `DELETE` act on the target system every minute. The form warns for them; use them only against endpoints that are safe to call that often. A failed check is not retried beyond the monitor's "alert after" setting.

## Headers
Up to 10 custom headers, each a name and a value. A name is at most 64 bytes and an HTTP token (letters, digits and ``!#$%&'*+-.^_`|~``); a value is at most 2048 bytes. A header that breaks a rule is refused with `422` on `headers[i].name` or `headers[i].value`.

- Refused: `Host`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Upgrade`, `TE`, `Trailer`, `Expect` and every `Proxy-*` header.
- `User-Agent` replaces the default `Proreta/1 (+uptime check)`.
- A name may appear once, in any letter case. Values may not contain line breaks or other control characters.

## Body
Text up to 64 KiB, for `POST`, `PUT`, `PATCH` and `DELETE`. It is sent as is. When the body is set and no `Content-Type` header is given, `application/json` is used. A `GET` or `HEAD` monitor cannot have a body.

## What is stored, and what is never shown
Header values and the body can hold tokens, so they are write-only:

- They are encrypted before they are stored (AES-256-GCM, bound to the organization and the monitor) with the keys in the Secret `<release>-request`, and are never returned by the API, written to logs, audit rows or check results.
- The monitor page shows the method, the header **names** and whether a body is set.
- When you edit a monitor, a saved header keeps its value if you leave the value empty, and the body is kept unless you replace it. Leave the new body empty to remove it.
- When you change the host, the port or the **Run from** location, or change the URL from `https` to `http`, enter the saved header values and the body again, or remove them. They are hidden, so Proreta does not carry them over to a new target. The API answers `422` on `http.headers` (or `http.headers[i].value`) and `http.body`, also when the request changes only `location`.
- The audit log records which fields changed (`http.headers`, `http.body`, `http.method`), never their content.

Installations that have no request keys (the Secret `<release>-request`, see the [chart README](../deploy/helm/proreta/README.md)) accept a method but refuse headers and a body with an error on the form.

## Check the content
By default a check looks only at the status code. The form section **Check the answer** adds one rule for the body. Proreta applies the rule after the status code matched.

| Answer must | The check passes when |
|---|---|
| Contain | the body contains the text |
| Not contain | the body does not contain the text |
| Have a JSON field | the body is JSON and the field has exactly the expected value |

- The text has at most 512 characters. Upper and lower case count.
- The JSON field is a path of names with dots between them, such as `status` or `checks.0.status`. A number selects an item of a list and starts at 0. The path has at most 10 parts. You cannot select a name that contains a dot.
- Write a string value without quotes. Write a number, `true`, `false` or `null` as the answer writes it: `1.0` is not equal to `1`. An object or a list never matches.
- The rule has no regular expressions and no variables.
- You cannot use the rule with `HEAD`, because that answer has no body.
- Everyone who can see the monitor can see the rule. **Do not enter a secret in it.** The audit log records only that `http.content` changed.
- The rule needs the request keys (the Secret `<release>-request`). The response time limit does not.

Proreta reads at most 256 KiB of the body, inside the 10 s timeout of the check. It asks for an uncompressed answer (`Accept-Encoding: identity`, unless the monitor sets this header) and does not open a compressed one. The answer is never stored, logged or shown. You see only the reason of the failure:

| Reason | Meaning |
|---|---|
| `unexpected_content` | The answer did not pass the rule. A missing JSON field has this reason too. |
| `content_too_large` | The body is larger than 256 KiB, and the text is not in the first 256 KiB. A JSON body over the limit always has this reason. |
| `unreadable_content` | The body is compressed, incomplete, not UTF-8 text or, for a JSON field, not JSON. |
| `timeout` | The body did not arrive before the timeout. |

A change of the rule starts the monitor again: its status is *unknown* until the next check. A result from before the change that a Specula delivers late can still set the status for that time.

## Response time limit
A limit in milliseconds, from 1 to 10000. A correct answer that took longer is a failed check with the reason `slow_response`. It counts for **Alert after** like any other failure. The time is the response time that the monitor page shows: from the start of the request, with DNS, TLS and redirects, to the response headers. It does not include the body.

Proreta applies the limit when it stores a result. A change of the limit applies from the next stored result and does not change the results before it. A result that a [Specula](runbooks/specula.md) delivers late is compared with the limit in force when it arrives.

## Upgrade and rollback
- During an upgrade, a process of the previous version ignores both settings. Add them after all Proreta processes run the new version.
- A monitor with a content rule at a Specula needs an executor that supports it. See [Specula](runbooks/specula.md#use-it-in-a-monitor). The response time limit works with every executor version.
- The server cannot go back to a version without these settings by a change of the image: an older version refuses to start on the newer database schema. Restore the database backup from before the upgrade ([install guide](install.md#upgrade)). The settings that you added after that backup are then lost.

## Redirects
A check with custom headers or a body follows redirects only on the same host. A redirect to another host ends the check with the error kind `redirect`, so a token or a body is never sent to a third party. A plain `GET` without headers or body keeps following redirects (up to three, HTTPS only) as before. Every hop goes through the same address checks as the first request. At a [Specula](runbooks/specula.md) there are no address checks, and a plain `GET` also follows a redirect to `http`. A check with custom headers or a body that starts with `https` does not: it ends with the error kind `redirect`, so a secret never leaves TLS.

## Back up the key
The request key is generated in the cluster like the other Secrets; see [Back up the secrets](install.md#back-up-the-secrets). If it is lost, the stored header values and bodies cannot be decrypted: the affected monitors fail their checks until you enter the values again.

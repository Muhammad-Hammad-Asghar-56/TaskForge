# Local runner protocol v1

Go starts one isolated-mode Python interpreter per operation with a 20 second deadline. One UTF-8 JSON object goes to stdin. One JSON receipt returns on stdout. Only Go handles approvals. The runner assumes a trusted local caller.

```json
{"v":1,"id":"0123456789abcdef01234567","project":"alpha","operation":"GetFile","path":"brief.txt","find":"","replace":"","expected":""}
```

GetFile writes a snapshot. PreviewEdit takes a unique literal find and replacement and computes hashes without changing the file. EditFile requires the preview's original SHA-256 in expected. Supported extensions are txt, md, json, csv, html, css, js, mjs, ts, tsx, py and go with a 512 KiB limit. Edits require UTF-8.

Success echoes v, id, project and operation with before, sha256 and size. Edits include the matched line. An error string indicates refusal or failure. Go verifies the result before marking it completed. This protocol is local only.

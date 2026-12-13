# PUL native preview rehearsal

Unpublished. Evaluation only. No stable API or migration promise. GitHub Releases is the proposed channel. The proposed first tag is v0.22.0-preview.1. Each tag must point permanently to the reviewed commit. Never replace a version. Announce withdrawals and breaking changes in release notes. Stop using withdrawn versions immediately. Report security issues privately to the maintainer via GitHub private vulnerability reporting where enabled. Keep credentials and receipts out of issues.

## Install an authenticated rehearsal kit

Use a private empty working directory on Linux x86-64 with Python 3.10+, writable temporary storage and loopback sockets. No Go, checkout, SDK or provider account is required. Other targets are build candidates pending direct ZIP tests. Never trust CI fixture keys for public releases.

Obtain install.py and the ZIP from the release operator. Obtain their two SHA-256 values and full commit separately through an authenticated channel. Stop without these. Set INSTALLER_SHA256, ZIP_SHA256, VERSION (without v) and COMMIT to the approved values. Do not copy a checksum from an unverified download.

~~~sh
python3 -I -c 'import hashlib,sys; sys.exit(hashlib.sha256(open("install.py","rb").read()).hexdigest()!=sys.argv[1])' "$INSTALLER_SHA256" &&
python3 -I -B install.py "pul-$VERSION-linux-amd64.zip" "$ZIP_SHA256" "$VERSION" "$COMMIT" preview
~~~

The installer checks archive and embedded digests, prints binary identity and runs f09_smoke.py in temporary state. It registers a local app, checks that an ungranted ONS request is denied before dispatch and verifies that only the operator can stop the server. Look for F09 native binary smoke PASS. Temporary credentials and SQLite data are cleaned up. Check ./preview/pul version against the approved record.

Close PUL before repeating the verified procedure for reinstall, upgrade or rollback. Keep user state outside preview. Back up the profile before changing versions and restore a matching backup for rollback. No earlier qualified version is known. To uninstall run python3 -I -B install.py uninstall preview from the original directory. Remove only the downloaded installer and ZIP afterwards.

## Troubleshooting

Check uname -m and the version record for target errors. Use the explicit executable path and a writable, executable private filesystem. If either digest or signature fails, stop and request a new authenticated record. Resolve configuration errors in a fresh profile. Allow local ephemeral ports for the smoke test. A missing named connection requires operator setup for that provider. Preserve modified or unmanaged files separately before retrying. If preview.previous exists after interruption, inspect it and restore the previous directory before another installation.

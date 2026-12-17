"""Check the new release through the local Caddy listener."""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
from uuid import UUID


class CheckFailed(Exception):
    pass


class Site:
    def __init__(self, domain, cookies):
        try:
            host = domain.encode("idna").decode("ascii")
        except UnicodeError:
            raise CheckFailed("Invalid DOMAIN") from None
        if not re.fullmatch(r"[a-zA-Z0-9.-]+", host):
            raise CheckFailed("Invalid or missing DOMAIN")
        self.origin = "https://" + host
        self.cookies = cookies
        self.csrf = ""

    def request(self, path, status=200, *, method="GET", payload=None, html=False, allow_not_found=False):
        command = [
            "curl", "--disable", "--silent", "--noproxy", "*",
            "--connect-to", "::127.0.0.1:443", "--connect-timeout", "4", "--max-time", "10",
            "--cookie", str(self.cookies), "--cookie-jar", str(self.cookies),
            "--request", method, "--write-out", "\n%{http_code}",
            "--header", "Origin: " + self.origin,
        ]
        if self.csrf:
            command += ["--header", "X-CSRF-Token: " + self.csrf]
        if payload is not None:
            command += ["--header", "Content-Type: application/json", "--data-binary", "@-"]
        result = subprocess.run(
            command + [self.origin + path],
            input=json.dumps(payload).encode() if payload is not None else b"",
            capture_output=True,
        )
        body, _, code = result.stdout.rpartition(b"\n")
        if result.returncode:
            raise CheckFailed(f"{method} {path}: curl exit {result.returncode}")
        if allow_not_found and code == b"404":
            return None
        if code != str(status).encode():
            raise CheckFailed(f"{method} {path}: expected HTTP {status}, got {code.decode(errors='replace')}")
        if html:
            if b"<html" not in body.lower():
                raise CheckFailed(f"{path}: expected an HTML page")
            return None
        if status != 204:
            try:
                return json.loads(body)
            except ValueError:
                raise CheckFailed(f"{path}: invalid JSON") from None

    def read_csrf(self):
        for line in self.cookies.read_text().splitlines():
            fields = line.split("\t")
            if len(fields) == 7 and fields[5] == "__Host-csrf_token":
                self.csrf = fields[6]
                return
        raise CheckFailed("Login did not return the secure CSRF cookie")


def contacts_enabled():
    # Match contactsFrom and telegramName in apps/web/src/lib/siteInfo.ts.
    email = os.getenv("CONTACT_EMAIL", "").strip()
    phone = os.getenv("CONTACT_PHONE", "").strip()
    telegram = os.getenv("CONTACT_TELEGRAM", "").strip()
    telegram = re.sub(r"^(?:(?:https?://)?(?:www\.)?(?:t|telegram)\.me/)?@?", "", telegram, flags=re.IGNORECASE).rstrip("/")
    return bool(
        re.fullmatch(r"[^\s@]+@[^\s@]+\.[^\s@]+", email)
        or re.search(r"[0-9]{5,}", re.sub(r"[^0-9+]", "", phone))
        or (re.fullmatch(r"[a-zA-Z0-9_]{4,32}", telegram)
            and telegram.lower() not in {"joinchat", "addstickers", "share", "proxy", "socks", "addlist", "addemoji"})
    )


def public_checks(site):
    if site.request("/api/readyz").get("status") != "ready":
        raise CheckFailed("API readiness response is invalid")
    support = site.request("/api/support/config").get("enabled")
    if type(support) is not bool:
        raise CheckFailed("Support configuration response is invalid")

    pages = ["/", "/catalog", "/tariffs", "/legal/privacy", "/legal/terms"]
    if support:
        pages += ["/lawyer", "/court"]
    catalog = site.request("/api/templates").get("templates", [])
    slug = next(
        (item["slug"] for item in catalog if re.fullmatch(r"[a-z0-9-]+", item.get("slug", ""))),
        None,
    )
    if not slug:
        raise CheckFailed("Catalog has no published templates")
    pages.append("/c/" + slug)
    for path in pages:
        site.request(path, html=True)
    site.request("/contacts", html=True, allow_not_found=not contacts_enabled())
    time.sleep(2)  # let the cached catalog regenerate with the live API
    site.request("/catalog", html=True)
    preview = site.request(f"/api/templates/{slug}/preview", method="POST", payload={"data": {}})
    if not preview.get("document", {}).get("blocks"):
        raise CheckFailed("Template preview contains no document blocks")
    return slug


def document_check(site, slug, email, password):
    response = site.request(
        "/api/auth/login", method="POST", payload={"email": email, "password": password},
    )
    site.read_csrf()
    try:
        if response.get("user", {}).get("role") != "user":
            raise CheckFailed("Post-deploy account must have the user role")
        created = site.request(
            "/api/documents", 201, method="POST",
            payload={"templateSlug": slug, "title": "Post-deploy check", "draft": True, "copy": True},
        )
        doc_id = str(UUID(created["document"]["id"]))
        path = "/api/documents/" + doc_id
        try:
            doc = site.request(path).get("document", {})
            if doc.get("id") != doc_id or doc.get("templateSlug") != slug:
                raise CheckFailed("Stored check document does not match the created one")
        finally:
            site.request(path, 204, method="DELETE")
    finally:
        site.request("/api/auth/logout", 204, method="POST")


def main():
    domain, mode = sys.argv[1:]
    email = os.getenv("DEPLOY_CHECK_EMAIL", "")
    password = os.getenv("DEPLOY_CHECK_PASSWORD", "")
    if mode == "full" and bool(email) != bool(password):
        raise CheckFailed("Set both DEPLOY_CHECK_EMAIL and DEPLOY_CHECK_PASSWORD")
    with tempfile.TemporaryDirectory(prefix="post-deploy-") as directory:
        site = Site(domain, Path(directory) / "cookies")
        for attempt in range(3):
            try:
                slug = public_checks(site)
                break
            except CheckFailed as error:
                if attempt == 2:
                    raise
                print(f"Post-deploy retry: {error}", file=sys.stderr)
                time.sleep(3)
        if mode == "full" and email:
            document_check(site, slug, email, password)
            print("Post-deploy document create/read/delete passed")
        elif mode == "full":
            print("Post-deploy document write check skipped: no dedicated account configured")
        print("Post-deploy public checks passed")


if __name__ == "__main__":
    try:
        main()
    except (CheckFailed, OSError, TypeError, KeyError, ValueError, AttributeError) as error:
        # Only known check messages can be printed. Never log response bodies or credentials.
        message = str(error) if isinstance(error, CheckFailed) else "unexpected response or local runtime failure"
        sys.exit("Post-deploy check failed: " + message)

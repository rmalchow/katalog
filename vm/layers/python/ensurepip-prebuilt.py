"""Patch ensurepip (vm/Dockerfile, stage python-layer): python3 -m venv copies a prebuilt pip.

Usage: python3 ensurepip-prebuilt.py ENSUREPIP_INIT_PY

`python3 -m venv DIR` runs ensurepip, which runs pip from its bundled wheel to install pip
into the venv: it compiles pip's sources twice (imported from the zip, then the installed
copy), about 50 s under unkernel. The patched ensurepip copies the same pip, installed
and compiled at build time, from ensurepip/_prebuilt/ into the venv and writes the
scripts pip would write; it falls back to the regular path for --root, --user, or a
target that already has pip (an upgrade).
"""
import sys

FUNC = r'''
# Katalog workbench: a prebuilt pip (vm/layers/python/ensurepip-prebuilt.py).
_KATALOG_PREBUILT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "_prebuilt")


def _katalog_prebuilt(root, user, altinstall, default_pip):
    import base64
    import hashlib
    import shutil
    import sysconfig
    if root or user or not os.path.isdir(_KATALOG_PREBUILT):
        return False
    site = sysconfig.get_path("purelib")
    scripts = sysconfig.get_path("scripts")
    if os.path.isdir(site) and any(n == "pip" or n.startswith("pip-") for n in os.listdir(site)):
        return False
    os.makedirs(site, exist_ok=True)
    os.makedirs(scripts, exist_ok=True)
    shutil.copytree(_KATALOG_PREBUILT, site, dirs_exist_ok=True, copy_function=shutil.copyfile)
    names = ["pip%d.%d" % sys.version_info[:2]]
    if not altinstall:
        names.append("pip%d" % sys.version_info[0])
    if default_pip:
        names.append("pip")
    body = ("#!%s\n# -*- coding: utf-8 -*-\nimport re\nimport sys\n"
            "from pip._internal.cli.main import main\nif __name__ == '__main__':\n"
            "    sys.argv[0] = re.sub(r'(-script\\.pyw|\\.exe)?$', '', sys.argv[0])\n"
            "    sys.exit(main())\n" % sys.executable).encode()
    digest = base64.urlsafe_b64encode(hashlib.sha256(body).digest()).rstrip(b"=").decode()
    record_lines = []
    for n in names:
        p = os.path.join(scripts, n)
        with open(p, "wb") as f:
            f.write(body)
        os.chmod(p, 0o755)
        record_lines.append("%s,sha256=%s,%d" % (os.path.relpath(p, site), digest, len(body)))
    for d in os.listdir(_KATALOG_PREBUILT):
        if d.endswith(".dist-info"):
            with open(os.path.join(site, d, "RECORD"), "a") as f:
                f.write("".join(l + "\n" for l in record_lines))
    return True

'''

CALL = '''    sys.audit("ensurepip.bootstrap", root)
'''

path = sys.argv[1]
src = open(path).read()
assert "_katalog_prebuilt" not in src, "already patched"
anchor = "def _bootstrap(*, root=None, upgrade=False, user=False,"
assert src.count(anchor) == 1 and src.count(CALL) == 1, "ensurepip changed: update this patch"
src = src.replace(anchor, FUNC.lstrip("\n") + "\n" + anchor)
src = src.replace(CALL, CALL + "\n    if _katalog_prebuilt(root, user, altinstall, default_pip):\n        return 0\n")
open(path, "w").write(src)

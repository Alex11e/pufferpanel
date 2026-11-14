#!/usr/bin/env python3
import ctypes
import getpass
import json
import os
import posixpath
import shutil
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
DATA = ROOT / "data"
LOCAL_FILESYSTEMS = {"ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "vfat", "exfat", "ntfs", "ntfs3", "f2fs"}


def fail(message):
    raise RuntimeError(message)


def docker(*args):
    return subprocess.run(["docker", *args], check=True, text=True, stdout=subprocess.PIPE).stdout.strip()


def offline():
    if docker("ps", "-q", "--filter", "name=^/pufferpanel$"):
        fail("A panel még fut. Állítsd le: docker compose -f deploy/docker-compose.yml stop -t 120 pufferpanel")
    if docker("ps", "-q", "--filter", "label=pufferpanel.server"):
        fail("PufferPanel-szerverkonténer még fut. Állítsd le a szervereket a mentés vagy visszaállítás előtt.")
    if docker("ps", "-q", "--filter", "label=com.docker.compose.service=docker-node"):
        fail("A külön Docker-node még fut; állítsd le a művelet előtt.")


def choose_mount():
    mounts = {}
    with open("/proc/self/mountinfo", encoding="utf-8") as source:
        for line in source:
            left, right = line.rstrip().split(" - ", 1)
            fields = left.split()
            fs = right.split()[0]
            if fs not in LOCAL_FILESYSTEMS:
                continue
            mount = fields[4]
            for encoded, decoded in (("\\040", " "), ("\\011", "\t"), ("\\012", "\n"), ("\\134", "\\")):
                mount = mount.replace(encoded, decoded)
            path = Path(mount)
            if path.is_dir() and "\n" not in mount and "\t" not in mount:
                mounts[mount] = fs
    paths = sorted(mounts)
    if not paths:
        fail("Nem található támogatott helyi, csatolt tárhely.")
    print("Helyi tárhelyek:")
    for i, mount in enumerate(paths, 1):
        space = shutil.disk_usage(mount).free / (1024 ** 3)
        print(f"{i}) {mount} ({mounts[mount]}, szabad: {space:.1f} GiB)")
    choice = input("Tárhely száma (0: megszakítás): ").strip()
    if choice == "0":
        return None
    if not choice.isdigit() or not 1 <= int(choice) <= len(paths):
        fail("Érvénytelen tárhelyszám.")
    return Path(paths[int(choice) - 1])


def passphrase(confirm=False):
    secret = getpass.getpass("Mentés jelszava: ")
    if not secret or "\n" in secret or "\r" in secret:
        fail("Üres vagy sortörést tartalmazó jelszó nem használható.")
    if confirm and secret != getpass.getpass("Jelszó újra: "):
        fail("A két jelszó nem egyezik.")
    return secret.encode("utf-8")


def gpg_process(args, secret, **kwargs):
    read_fd, write_fd = os.pipe()
    try:
        process = subprocess.Popen(
            ["gpg", "--batch", "--yes", "--pinentry-mode", "loopback", "--passphrase-fd", str(read_fd), *args],
            pass_fds=(read_fd,), **kwargs
        )
    except Exception:
        os.close(read_fd)
        os.close(write_fd)
        raise
    os.close(read_fd)
    try:
        with os.fdopen(write_fd, "wb") as stream:
            stream.write(secret + b"\n")
    except Exception:
        process.kill()
        process.wait()
        raise
    return process


def check_source():
    if DATA.is_symlink() or not DATA.is_dir():
        fail("A szokásos data könyvtár nem található vagy szimbolikus hivatkozás.")
    for name in ("config", "data", "logs"):
        if (DATA / name).is_symlink() or not (DATA / name).is_dir():
            fail(f"A data/{name} könyvtár hiányzik vagy szimbolikus hivatkozás.")
    config = DATA / "config" / "config.json"
    with config.open(encoding="utf-8") as stream:
        settings = json.load(stream)
    db = settings.get("panel", {}).get("database", {})
    root = settings.get("daemon", {}).get("data", {}).get("root", "/var/lib/pufferpanel")
    if db.get("dialect", "sqlite3") != "sqlite3" or db.get("url") != "file:/var/lib/pufferpanel/database.db?cache=shared" or root != "/var/lib/pufferpanel":
        fail("Nem alapértelmezett adatbázis vagy adatkönyvtár: ehhez külön mentés szükséges.")
    if not (DATA / "data" / "database.db").is_file():
        fail("A panel SQLite-adatbázisa nem található.")
    details = json.loads(docker("inspect", "pufferpanel"))[0]
    mounts = {m["Destination"]: m for m in details["Mounts"]}
    for destination, source in (
        ("/etc/pufferpanel", DATA / "config"),
        ("/var/lib/pufferpanel", DATA / "data"),
        ("/var/log/pufferpanel", DATA / "logs"),
    ):
        mount = mounts.get(destination, {})
        if mount.get("Type") != "bind" or Path(mount.get("Source", "")).resolve() != source.resolve():
            fail(f"Nem alapértelmezett Docker-kötet: {destination}. Külön mentés szükséges.")
    for entry in details["Config"].get("Env") or []:
        if entry.startswith(("PUFFER_PANEL_DATABASE_", "PUFFER_DAEMON_DATA_")):
            fail("A Docker-környezet felülírja az adatbázis vagy a daemon adatbeállításait.")


def create_backup(mount):
    offline()
    check_source()
    folder = mount / "pufferpanel-backups"
    if os.path.commonpath((str(DATA.resolve()), str(folder.resolve()))) == str(DATA.resolve()):
        fail("A mentés célja nem lehet a panel adatkönyvtárában.")
    folder.mkdir(mode=0o700, exist_ok=True)
    if folder.is_symlink() or not folder.is_dir():
        fail("A mentés célkönyvtára nem lehet szimbolikus hivatkozás.")
    secret = passphrase(confirm=True)
    fd, temporary = tempfile.mkstemp(prefix=".pufferpanel-", suffix=".partial", dir=folder)
    os.close(fd)
    final = str(Path(temporary).with_suffix(".tar.gz.gpg"))
    proc = None
    try:
        proc = gpg_process(["--cipher-algo", "AES256", "--symmetric", "--output", temporary], secret, stdin=subprocess.PIPE)
        try:
            validator = ArchiveValidator()
            with tarfile.open(fileobj=proc.stdin, mode="w|gz", dereference=False) as archive:
                def validate(member):
                    validator.check(member)
                    return member
                archive.add(DATA, arcname="data", recursive=True, filter=validate)
            validator.complete()
        finally:
            proc.stdin.close()
        if proc.wait() != 0:
            fail("A mentés titkosítása sikertelen.")
        move_no_replace(temporary, final)
        print(f"Mentés elkészült: {final}")
    finally:
        if proc is not None and proc.poll() is None:
            proc.terminate()
            proc.wait()
        if os.path.exists(temporary):
            os.unlink(temporary)


class ArchiveValidator:
    def __init__(self):
        self.seen = set()
        self.symlinks = set()
        self.regular = set()
        self.directories = set()

    def check(self, member):
        name = member.name.rstrip("/")
        if not name or name.startswith("/") or any(part in ("", ".", "..") for part in name.split("/")):
            fail("Érvénytelen útvonal a mentésben.")
        if name != "data" and not name.startswith("data/"):
            fail("Ismeretlen tartalom a mentésben.")
        if name in self.seen:
            fail("Ismétlődő útvonal a mentésben.")
        parents = name.split("/")
        if any("/".join(parents[:i]) in self.symlinks for i in range(1, len(parents))):
            fail("A mentés szimbolikus hivatkozáson keresztül ír.")
        if not (member.isdir() or member.isfile() or member.issym() or member.islnk()):
            fail("Nem támogatott fájltípus a mentésben.")
        if member.issym():
            target = posixpath.normpath(posixpath.join(posixpath.dirname(name), member.linkname))
            if member.linkname.startswith("/") or (target != "data" and not target.startswith("data/")):
                fail("A mentés kifelé mutató szimbolikus hivatkozást tartalmaz.")
            if any(path.startswith(name + "/") for path in self.seen):
                fail("Érvénytelen szimbolikus hivatkozás a mentésben.")
            self.symlinks.add(name)
        if member.islnk() and member.linkname not in self.regular:
            fail("Érvénytelen merev hivatkozás a mentésben.")
        self.seen.add(name)
        if member.isfile():
            self.regular.add(name)
        if member.isdir():
            self.directories.add(name)

    def complete(self):
        if not {"data", "data/config", "data/data", "data/logs"}.issubset(self.directories) or not {"data/data/database.db", "data/config/config.json"}.issubset(self.regular):
            fail("A mentésből hiányoznak a panel szükséges adatai.")


def archive_members(archive, staging):
    validator = ArchiveValidator()
    for member in archive:
        validator.check(member)
        archive.extract(member, staging, numeric_owner=True)
    validator.complete()


def move_no_replace(source, destination):
    libc = ctypes.CDLL(None, use_errno=True)
    rename = getattr(libc, "renameat2", None)
    if rename is None:
        fail("A rendszer nem támogatja a biztonságos, felülírás nélküli visszaállítást.")
    rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    rename.restype = ctypes.c_int
    if rename(-100, os.fsencode(source), -100, os.fsencode(destination), 1) != 0:
        error = ctypes.get_errno()
        raise OSError(error, os.strerror(error), str(destination))


def restore_backup(mount):
    folder = mount / "pufferpanel-backups"
    if folder.is_symlink() or not folder.is_dir():
        fail("Ezen a tárhelyen nincs pufferpanel-backups könyvtár.")
    backups = sorted(p for p in folder.iterdir() if p.name.endswith(".tar.gz.gpg") and p.is_file() and not p.is_symlink())
    if not backups:
        fail("Ezen a tárhelyen nem található mentés.")
    for i, path in enumerate(backups, 1):
        print(f"{i}) {path.name}")
    choice = input("Mentés száma (0: megszakítás): ").strip()
    if choice == "0":
        return
    if not choice.isdigit() or not 1 <= int(choice) <= len(backups):
        fail("Érvénytelen mentésszám.")
    offline()
    if DATA.exists() or DATA.is_symlink():
        fail(f"A {DATA} már létezik. Áthelyezéséről vagy megőrzéséről előbb gondoskodj; nem írjuk felül.")
    secret = passphrase()
    staging = Path(tempfile.mkdtemp(prefix=".pufferpanel-restore-", dir=ROOT))
    proc = None
    try:
        proc = gpg_process(["--decrypt", str(backups[int(choice) - 1])], secret, stdout=subprocess.PIPE)
        try:
            with tarfile.open(fileobj=proc.stdout, mode="r|gz") as archive:
                archive_members(archive, staging)
            while proc.stdout.read(1024 * 1024):
                pass
        finally:
            proc.stdout.close()
        if proc.wait() != 0:
            fail("A jelszó hibás vagy a mentés sérült; visszaállítás megszakítva.")
        move_no_replace(staging / "data", DATA)
        print(f"Visszaállítva: {DATA}. A panelt külön indítsd el.")
    finally:
        if proc is not None and proc.poll() is None:
            proc.terminate()
            proc.wait()
        shutil.rmtree(staging)


def main():
    if sys.platform != "linux" or os.geteuid() != 0:
        fail("A mentő Linuxon, root jogosultsággal futtatható.")
    if len(sys.argv) != 2 or sys.argv[1] not in ("backup", "restore"):
        fail("Használat: sudo python3 backup-panel.py backup|restore")
    for tool in ("docker", "gpg"):
        if shutil.which(tool) is None:
            fail(f"Hiányzó program: {tool}")
    mount = choose_mount()
    if mount is not None:
        if sys.argv[1] == "backup":
            create_backup(mount)
        else:
            restore_backup(mount)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, tarfile.TarError, subprocess.SubprocessError) as error:
        print(f"Hiba: {error}", file=sys.stderr)
        sys.exit(1)

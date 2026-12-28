"""Exercise an installed Reader against a disposable Open LMS server and database."""
from collections import Counter
from http.client import HTTPConnection
from http.cookiejar import CookieJar
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
from queue import Queue
import secrets
import ssl
import subprocess
import threading
import time
import urllib.request as net
import uuid

HERE = Path(__file__).resolve().parent
BINARY = HERE.parents[1] / "bin" / "open-lms"
ORIGIN = "https://localhost:10443"
BACKEND = ("127.0.0.1", 8095)
TLS = Path(os.environ["READER_TLS"])
offline = threading.Event()
attempts = Counter()
ios = os.getenv("READER_IOS_SIMULATOR")
events = Queue()
blocked = threading.Event()
fixture = {}


class Proxy(BaseHTTPRequestHandler):
    """Drop mobile requests during the outage while leaving the web API reachable."""
    def forward(self):
        if ios and self.path == "/fixture" and self.command == "GET":
            data = json.dumps(fixture).encode()
            self.send_response_only(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        if ios and self.path.startswith("/fixture/") and self.command == "POST":
            event = self.path.split("/")[-1]
            if event == "disconnect":
                offline.set()
            self.send_response_only(204)
            self.end_headers()
            events.put(event)
            return
        if not self.path.startswith("/api/"):
            self.send_error(404)
            return
        mobile = self.path.startswith("/api/mobile/")
        if mobile and offline.is_set():
            if self.path.endswith("/complete"):
                blocked.set()
            self.close_connection = True
            return
        upstream = HTTPConnection(*BACKEND, timeout=120)
        try:
            body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
            upstream.request(self.command, self.path, body, dict(self.headers))
            result = upstream.getresponse()
            if mobile and self.path.endswith("/complete"):
                attempts[result.status] += 1
            data = result.read()
            self.send_response_only(result.status)
            for key, value in result.getheaders():
                if key.lower() not in ("transfer-encoding", "content-length", "connection"):
                    self.send_header(key, value)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        finally:
            upstream.close()

    do_GET = do_POST = do_PUT = do_DELETE = forward


context = ssl.create_default_context(cafile=str(TLS / "ca.crt"))
client = net.build_opener(net.HTTPCookieProcessor(CookieJar()), net.HTTPSHandler(context=context))


def api(method, path, data=None):
    body = json.dumps(data).encode() if data is not None else None
    req = net.Request(ORIGIN + "/api" + path, body, {"Content-Type": "application/json"}, method=method)
    with client.open(req, timeout=150) as response:
        raw = response.read()
        return json.loads(raw) if raw else None


def admin():
    email = f"reader-{uuid.uuid4()}@example.org"
    password = secrets.token_hex(20)
    link = subprocess.check_output([BINARY, "create-admin", "-email", email, "-name", "Reader"], text=True)
    api("POST", "/auth/set-password", {"token": link.strip().split("#")[-1], "password": password})
    api("POST", "/auth/login", {"email": email, "password": password})
    return api("GET", "/me")["id"]


def assign(path, user):
    api("POST", path + "/learners", {"user_ids": [user], "group_ids": []})


def course(name, user):
    course_id = api("POST", "/courses", {"title": "Course " + name})["id"]
    path = f"/courses/{course_id}"
    chapters = [{"id": None, "title": "Chapter", "lessons": []}]
    chapter = api("PUT", path + "/outline", {"chapters": chapters})["chapters"][0]
    title = "Page " + name
    lesson = api("POST", path + "/lessons", {"chapter_id": chapter["id"], "title": title, "kind": "page"})
    api("PUT", path + "/lessons/" + str(lesson["id"]), {"title": title, "body": "Reading " + name})
    api("POST", path + "/publish")
    assign(path, user)
    return path


def simctl(action, *args):
    subprocess.run(["xcrun", "simctl", action, ios, *args], check=True, timeout=900)


def simulator_flow(name, code):
    app = "org.openlms.reader"
    expected = {"download": ["disconnect", "queued"], "offline": ["restored"], "reconnect": ["synchronized"]}
    fixture.update(phase=name, token=code)
    simctl("launch", app)
    for event in expected[name]:
        result = events.get(timeout=360)
        print(f"Simulator reported {result} during {name}", flush=True)
        assert result == event, (result, event)
    if name == "download":
        assert blocked.is_set(), "No offline submission attempted"
    simctl("terminate", app)


def flow(name, code=None):
    if ios:
        return simulator_flow(name, code)
    env = os.environ.copy()
    if code:
        env["MAESTRO_PAIR_CODE"] = code
    subprocess.run(["maestro", "test", str(HERE / (name + ".yaml"))], env=env, check=True, timeout=300)


def check():
    user = admin()
    a = course("A", user)
    b = course("B", user)
    code = api("POST", "/my/device")["token"]
    if os.getenv("GITHUB_ACTIONS") == "true":
        print("::add-mask::" + code, flush=True)
    try:
        if ios:
            # Seed the database before the simulator consumes the runner's memory.
            print("Courses ready. Booting iOS simulator.", flush=True)
            simctl("bootstatus", "-b")
            simctl("keychain", "add-root-cert", TLS / "ca.crt")
            simctl("install", os.environ["READER_IOS_APP"])
        flow("download", code)
        offline.set()
        flow("offline")
        for path in (a, b):
            assert not api("GET", "/my" + path)["lessons"][0]["done"]
        api("DELETE", b + "/learners/" + str(user))
        assign(b, user)
        offline.clear()
        flow("reconnect")
        completed = api("GET", "/my" + a)
        stale = api("GET", "/my" + b)
        assert completed["completed_at"] and completed["lessons"][0]["done"]
        assert not stale.get("completed_at") and not stale["lessons"][0]["done"]
        assert attempts == {204: 1, 409: 1}, attempts
        print("One completion accepted. One stale enrollment rejected. Both verified through the web API.")
    finally:
        api("DELETE", "/my/device")


def main():
    os.environ.update(BASE_URL=ORIGIN, LISTEN_ADDR="127.0.0.1:8095")
    server_context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    server_context.load_cert_chain(TLS / "localhost.crt", TLS / "localhost.key")
    subprocess.run([BINARY, "migrate"], check=True)
    server = subprocess.Popen([BINARY, "serve"])
    try:
        for _ in range(100):
            if server.poll() is not None:
                raise RuntimeError("Open LMS did not start")
            try:
                net.urlopen("http://127.0.0.1:8095/readyz", timeout=1).close()
                break
            except OSError:
                time.sleep(0.1)
        else:
            raise RuntimeError("Open LMS did not become ready")
        with ThreadingHTTPServer(("127.0.0.1", 10443), Proxy) as proxy:
            proxy.socket = server_context.wrap_socket(proxy.socket, server_side=True)
            threading.Thread(target=proxy.serve_forever, daemon=True).start()
            check()
    finally:
        server.terminate()
        server.wait(timeout=90)


if __name__ == "__main__":
    main()

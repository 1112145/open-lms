// Local TLS termination for the test services. No keys or source files are served.
import { readFileSync } from 'node:fs';
import http from 'node:http';
import https from 'node:https';

const tls = { cert: readFileSync(process.argv[2]), key: readFileSync(process.argv[3]) };
const loopback = '127.0.0.1';

function relay(port, path, req, res) {
  const headers = { ...req.headers, 'x-forwarded-proto': 'https' };
  const upstream = http.request({ port, hostname: loopback, method: req.method, headers, path }, response => {
    res.writeHead(response.statusCode, response.headers);
    response.pipe(res);
  });
  upstream.on('error', () => {
    res.writeHead(502);
    res.end();
  });
  req.pipe(upstream);
}

for (const port of [3398, 3399, 8090]) {
  https.createServer(tls, (req, res) => relay(port, req.url, req, res)).listen(port + 2000, loopback);
}

// ADL's test adapter appends a slash and then requests "/statements".
// Jetty rejects the resulting empty path segment. Only normalize that read.
http.createServer((req, res) => {
  if (req.method !== 'GET' || !req.url.startsWith('/xapi//statements?')) {
    res.writeHead(404);
    res.end();
    return;
  }
  relay(3399, req.url.replace('/xapi//statements?', '/xapi/statements?'), req, res);
}).listen(3400, loopback);

import * as http from "node:http";

async function readStdin(): Promise<Buffer> {
  const chunks: Buffer[] = [];
  for await (const chunk of process.stdin) chunks.push(Buffer.from(chunk));
  return Buffer.concat(chunks);
}

async function main(): Promise<void> {
  const [url, token] = process.argv.slice(2);
  if (!url || !token) return;
  try {
    const payload = await readStdin();
    const target = new URL(url);
    const answer = await new Promise<Buffer>((resolve, reject) => {
      const req = http.request({
        method: "POST",
        hostname: target.hostname,
        port: target.port,
        path: target.pathname + target.search,
        headers: {
          "Content-Type": "application/json",
          "Content-Length": payload.length,
          "X-FoxxyCode-Token": token,
        },
        timeout: 58_000,
      }, (res) => {
        if (res.statusCode !== 200) {
          res.resume();
          resolve(Buffer.alloc(0));
          return;
        }
        const chunks: Buffer[] = [];
        res.on("data", (chunk) => chunks.push(Buffer.from(chunk)));
        res.on("end", () => resolve(Buffer.concat(chunks)));
      });
      req.on("timeout", () => req.destroy(new Error("hook request timed out")));
      req.on("error", reject);
      req.end(payload);
    });
    if (answer.length) process.stdout.write(answer);
  } catch {
    // An unavailable IDE declines the hook and leaves local execution in place.
  }
}

void main();

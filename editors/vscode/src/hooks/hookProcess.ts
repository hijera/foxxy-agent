import * as http from "node:http";
import { readFileSync } from "node:fs";

async function readStdin(): Promise<Buffer> {
  const chunks: Buffer[] = [];
  for await (const chunk of process.stdin) chunks.push(Buffer.from(chunk));
  return Buffer.concat(chunks);
}

function unknownOutcome(): void {
  process.stdout.write(JSON.stringify({
    hookSpecificOutput: {
      hookEventName: "ToolExecute",
      handled: true,
      toolError: "IDE hook outcome is unknown; inspect the file effect before retrying",
    },
  }));
}

async function main(): Promise<void> {
  const [url, tokenFile] = process.argv.slice(2);
  if (!url || !tokenFile) return;
  let delivered = false;
  try {
    const token = readFileSync(tokenFile, "utf8").trim();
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
          if (res.statusCode === 400 || res.statusCode === 401 || res.statusCode === 413) {
            delivered = false;
          }
          resolve(Buffer.alloc(0));
          return;
        }
        const chunks: Buffer[] = [];
        res.on("data", (chunk) => chunks.push(Buffer.from(chunk)));
        res.on("end", () => resolve(Buffer.concat(chunks)));
      });
      req.on("timeout", () => req.destroy(new Error("hook request timed out")));
      req.on("error", (error: NodeJS.ErrnoException) => {
        if (error.code === "ECONNREFUSED" || error.code === "ENOTFOUND" || error.code === "EHOSTUNREACH") {
          delivered = false;
        }
        reject(error);
      });
      delivered = true;
      req.end(payload);
    });
    if (answer.length) process.stdout.write(answer);
    else if (delivered) unknownOutcome();
  } catch {
    if (delivered) unknownOutcome();
  }
}

void main();

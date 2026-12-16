import { execCapture } from "../binary/execCapture";

export enum BackendKind {
  FOXXYCODE = "foxxycode",
  CODDY = "coddy",
}

export function detectBackendKind(httpHelp: string): BackendKind {
  // The executable path in Usage is unquoted, even under Program Files.
  const coddyUsage = /^[ \t]*(?:[^\s\\/]*[\\/](?:[^\r\n]*[\\/])?)?coddy(?:\.exe)?[ \t]+(?:http|serve)\b/im;
  return coddyUsage.test(httpHelp) ? BackendKind.CODDY : BackendKind.FOXXYCODE;
}

export function hasNativeIdeApi(kind: BackendKind): boolean {
  return kind === BackendKind.FOXXYCODE;
}

export async function detectBinaryBackend(
  binary: string,
  run: (cmd: string, args: string[]) => Promise<{ stdout: string }> = execCapture,
): Promise<BackendKind> {
  try {
    return detectBackendKind((await run(binary, ["http", "--help"])).stdout);
  } catch {
    return BackendKind.FOXXYCODE;
  }
}

import path from "node:path";

/**
 * Where a portable build keeps its profile.
 *
 * The standalone archive ships a `portable.flag` next to the executable. When
 * that flag is present the profile belongs beside the executable, so the
 * extracted folder stays self-contained and carries no trace in the user's
 * profile. The folder is not always writable though - an archive extracted to a
 * read-only share, a mounted image, or a protected directory carries the flag
 * but cannot hold a Postgres cluster - so the writability of the target is
 * probed before the redirect and a refusal falls back to Electron's default
 * profile with a warning.
 *
 * Kept as a pure decision so the three outcomes can be tested without Electron.
 */
export type PortableProfile =
  | { kind: "installed" }
  | { kind: "portable"; userData: string }
  | { kind: "fallback"; attemptedDir: string };

export interface PortableProbe {
  isDev: boolean;
  exeDir: string;
  hasFlag: boolean;
  isWritable: (dir: string) => boolean;
}

export const PORTABLE_FLAG = "portable.flag";
export const PORTABLE_DATA_DIR = "userdata";

export function decidePortableProfile(probe: PortableProbe): PortableProfile {
  if (probe.isDev || !probe.hasFlag) {
    return { kind: "installed" };
  }
  const userData = path.join(probe.exeDir, PORTABLE_DATA_DIR);
  if (probe.isWritable(userData)) {
    return { kind: "portable", userData };
  }
  return { kind: "fallback", attemptedDir: userData };
}

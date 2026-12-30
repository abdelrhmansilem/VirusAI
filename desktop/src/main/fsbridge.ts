import fs from "node:fs/promises";
import fsSync from "node:fs";
import path from "node:path";

export interface DirEntry {
  name: string;
  path: string; // relative to the workspace root
  dir: boolean;
  size: number;
  mtime: number;
}

const SKIP = new Set([".git", "node_modules", ".next", "__pycache__", ".venv", "dist"]);

/**
 * File access for the Files pane, jailed to one workspace root.
 *
 * Every method takes a path relative to the root and re-checks the resolved
 * result. The renderer is a Chromium page that will hold attacker-controlled
 * content during a hunt, so it is treated as untrusted: it can never name a
 * path outside the root, and never follows a symlink out of it.
 */
export class FsBridge {
  private realRoot: string;

  constructor(private root: string) {
    this.root = path.resolve(root);
    this.realRoot = FsBridge.resolveRealRootSync(this.root);
  }

  private static resolveRealRootSync(root: string): string {
    try {
      return fsSync.realpathSync.native(root);
    } catch {
      return root;
    }
  }

  setRoot(root: string): void {
    this.root = path.resolve(root);
    this.realRoot = FsBridge.resolveRealRootSync(this.root);
  }

  getRoot(): string {
    return this.root;
  }

  private resolve(rel: string): string {
    const target = path.resolve(this.realRoot, rel || ".");
    const relative = path.relative(this.realRoot, target);
    if (relative.startsWith("..") || path.isAbsolute(relative)) {
      throw new Error("path escapes the workspace root");
    }
    return target;
  }

  private async resolveReal(rel: string): Promise<string> {
    const target = this.resolve(rel);
    try {
      const real = await fs.realpath(target);
      const relative = path.relative(this.realRoot, real);
      if (relative.startsWith("..") || path.isAbsolute(relative)) {
        throw new Error("path escapes the workspace root through a link");
      }
      return real;
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== "ENOENT") throw err;
      // Target does not exist yet: walk up to the nearest existing ancestor and
      // resolve its real path so a symlinked parent directory cannot escape the
      // workspace root on write, mkdir, or rename (cwe-61).
      const missing: string[] = [];
      let cur = target;
      while (true) {
        const parent = path.dirname(cur);
        if (parent === cur) {
          throw new Error("path escapes the workspace root through a link");
        }
        missing.unshift(path.basename(cur));
        cur = parent;
        try {
          const realAncestor = await fs.realpath(cur);
          const relAncestor = path.relative(this.realRoot, realAncestor);
          if (relAncestor.startsWith("..") || path.isAbsolute(relAncestor)) {
            throw new Error("path escapes the workspace root through a link");
          }
          const resolved = path.join(realAncestor, ...missing);
          const relFinal = path.relative(this.realRoot, resolved);
          if (relFinal.startsWith("..") || path.isAbsolute(relFinal)) {
            throw new Error("path escapes the workspace root through a link");
          }
          return resolved;
        } catch (ancestorErr) {
          if ((ancestorErr as NodeJS.ErrnoException).code !== "ENOENT") throw ancestorErr;
        }
      }
    }
  }

  async list(rel: string, showHidden = false): Promise<DirEntry[]> {
    const dir = await this.resolveReal(rel);
    const entries = await fs.readdir(dir, { withFileTypes: true });
    const out: DirEntry[] = [];
    for (const entry of entries) {
      if (!showHidden && SKIP.has(entry.name)) continue;
      const full = path.join(dir, entry.name);
      let size = 0;
      let mtime = 0;
      try {
        const st = await fs.stat(full);
        size = st.size;
        mtime = st.mtimeMs;
      } catch {
        continue;
      }
      out.push({
        name: entry.name,
        path: path.relative(this.realRoot, full).split(path.sep).join("/"),
        dir: entry.isDirectory(),
        size,
        mtime,
      });
    }
    out.sort((a, b) => (a.dir === b.dir ? a.name.localeCompare(b.name) : a.dir ? -1 : 1));
    return out;
  }

  async read(rel: string): Promise<string> {
    const file = await this.resolveReal(rel);
    const st = await fs.stat(file);
    if (st.size > 5 * 1024 * 1024) throw new Error("file is larger than 5 MB");
    return fs.readFile(file, "utf8");
  }

  async write(rel: string, content: string): Promise<void> {
    const file = await this.resolveReal(rel);
    await fs.mkdir(path.dirname(file), { recursive: true });
    await fs.writeFile(file, content, "utf8");
  }

  async mkdir(rel: string): Promise<void> {
    await fs.mkdir(await this.resolveReal(rel), { recursive: true });
  }

  async rename(fromRel: string, toRel: string): Promise<void> {
    const from = await this.resolveReal(fromRel);
    const to = await this.resolveReal(toRel);
    await fs.mkdir(path.dirname(to), { recursive: true });
    await fs.rename(from, to);
  }

  async remove(rel: string): Promise<void> {
    const target = await this.resolveReal(rel);
    if (target === this.root || target === this.realRoot) throw new Error("refusing to delete the workspace root");
    await fs.rm(target, { recursive: true, force: true });
  }

  async stat(rel: string): Promise<DirEntry | null> {
    try {
      const full = await this.resolveReal(rel);
      const st = await fs.stat(full);
      return {
        name: path.basename(full),
        path: rel,
        dir: st.isDirectory(),
        size: st.size,
        mtime: st.mtimeMs,
      };
    } catch {
      return null;
    }
  }
}

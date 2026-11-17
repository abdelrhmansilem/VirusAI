import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "VirusAI",
  version: packageJson.version,
  copyright: `© ${currentYear}, VirusAI.`,
  meta: {
    title: "VirusAI — Offensive Security Workspace",
    description: "Desktop workspace for autonomous and manual offensive security work",
  },
};

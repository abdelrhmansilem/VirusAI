const fs = require('fs');
const path = require('path');

const distDir = path.join(__dirname, '..', 'server', 'webui', 'dist');

function walk(dir) {
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walk(full);
    } else if (entry.name.endsWith('.js')) {
      let content = fs.readFileSync(full, 'utf8');
      let modified = false;

      // 1. Replace useState("primary") with useState("auto")
      if (content.includes('useState("primary")')) {
        content = content.replaceAll('useState("primary")', 'useState("auto")');
        modified = true;
        console.log(`[patch] Replaced useState("primary") in ${entry.name}`);
      }

      // 2. Replace selectedAgent fallback from "primary" to "auto"
      if (content.includes('selectedAgent||"primary"')) {
        content = content.replaceAll('selectedAgent||"primary"', 'selectedAgent||"auto"');
        modified = true;
        console.log(`[patch] Replaced selectedAgent||"primary" in ${entry.name}`);
      }

      if (modified) {
        fs.writeFileSync(full, content, 'utf8');
      }
    }
  }
}

walk(distDir);
console.log('[patch] Completed scanning and patching server/webui/dist');

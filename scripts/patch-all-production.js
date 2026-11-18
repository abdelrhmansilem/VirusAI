const fs = require('fs');
const path = require('path');

const distDir = path.join(__dirname, '..', 'server', 'webui', 'dist');

let totalPatchedFiles = 0;
let totalPatchesApplied = 0;

function patchContent(content, filename) {
  let modified = false;

  // 1. Remove Fake Intercept Queue & Initial Fake Form State
  // Matches useState([{id:"int-1", ... toLocaleTimeString()}])
  const interceptRegex = /useState\(\[\{id:"int-1",method:"POST",url:"https:\/\/target\.com\/api\/v1\/auth\/session"[\s\S]*?toLocaleTimeString\(\)\}\]\)/g;
  if (interceptRegex.test(content)) {
    content = content.replace(interceptRegex, 'useState([])');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared fake interceptQueue in ${filename}`);
  }

  // Matches useState("int-1") -> useState(null)
  if (content.includes('useState("int-1")')) {
    content = content.replaceAll('useState("int-1")', 'useState(null)');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared activeInterceptId in ${filename}`);
  }

  // Matches useState("https://target.com/api/v1/auth/session") -> useState("")
  if (content.includes('useState("https://target.com/api/v1/auth/session")')) {
    content = content.replaceAll('useState("https://target.com/api/v1/auth/session")', 'useState("")');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared intercept url in ${filename}`);
  }

  // Matches initialInterceptRaw constant: S='POST /api/v1/auth/session ... "debug": true\n}'
  const rawConstRegex = /='POST \/api\/v1\/auth\/session HTTP\/1\.1\\nHost: target\.com[^\']*?"debug": true\\n}'/g;
  if (rawConstRegex.test(content)) {
    content = content.replace(rawConstRegex, '=""');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared initialInterceptRaw constant in ${filename}`);
  }

  // Matches useState with elevate_privileges payload
  const elevatePayloadRegex = /useState\('\{\\n  "role": "user",\\n  "action": "elevate_privileges"[\s\S]*?\}'\)/g;
  if (elevatePayloadRegex.test(content)) {
    content = content.replace(elevatePayloadRegex, 'useState("")');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared elevate_privileges body in ${filename}`);
  }

  // Matches useState with Host: target.com headers
  const interceptHeadersRegex = /useState\("Host: target\.com\\nUser-Agent: Mozilla\/5\.0[^\"]*"\)/g;
  if (interceptHeadersRegex.test(content)) {
    content = content.replace(interceptHeadersRegex, 'useState("")');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared intercept headers in ${filename}`);
  }

  // 2. Remove Mock Traffic (tx-1, tx-2, tx-3) in catch blocks
  const txRegex = /catch\{0===\w+\.length&&\w+\(\[\{id:"tx-1"[\s\S]*?resp_len:32\}\]\)\}/g;
  if (txRegex.test(content)) {
    content = content.replace(txRegex, 'catch{}');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared mock traffic fallback (tx-1..3) in ${filename}`);
  }

  // 3. Remove Mock Traffic Detail (admin@target.com)
  const detailMockRegex = /200===\w+\.status\?'\{\\n  "status": "success"[^\}]*admin@target\.com[^\}]*\}'[^\)]*\)/g;
  if (detailMockRegex.test(content)) {
    content = content.replace(detailMockRegex, '""');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared mock traffic detail (admin@target.com) in ${filename}`);
  }

  // 4. Remove Mock Findings (Blind SQL, IDOR, CORS) in catch blocks
  const findingsMockRegex = /catch\{if\(0===\w+\.length\)\{let \w+=\[\{id:1,name:"Blind SQL Injection[\s\S]*?toISOString\(\)\}\];\w+\(\w+\),\w+\(\w+\[0\]\)\}\}/g;
  if (findingsMockRegex.test(content)) {
    content = content.replace(findingsMockRegex, 'catch{}');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Cleared mock findings (Blind SQL, IDOR, CORS) in ${filename}`);
  }

  // 5. Replace Default Google URLs with about:blank
  if (content.includes('"https://www.google.com"')) {
    content = content.replaceAll('"https://www.google.com"', '"about:blank"');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Replaced https://www.google.com with about:blank in ${filename}`);
  }
  if (content.includes('"https://www.google.com/"')) {
    content = content.replaceAll('"https://www.google.com/"', '""');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Replaced https://www.google.com/ with "" in ${filename}`);
  }

  // 6. Replace Default Proxy URL in browser initial tab
  if (content.includes('url:"http://127.0.0.1:8791"')) {
    content = content.replaceAll('url:"http://127.0.0.1:8791"', 'url:"about:blank"');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Replaced default tab url 127.0.0.1:8791 with about:blank in ${filename}`);
  }

  // 7. Replace Scope and Target Defaults
  if (content.includes('["*.target.com"]')) {
    content = content.replaceAll('["*.target.com"]', '["127.0.0.1","localhost"]');
    modified = true;
    totalPatchesApplied++;
    console.log(`[patch] Replaced scope default with localhost in ${filename}`);
  }
  if (content.includes('target.example.com')) {
    content = content.replaceAll('target.example.com', 'localhost');
    modified = true;
    totalPatchesApplied++;
  }
  if (content.includes('api.target.com')) {
    content = content.replaceAll('api.target.com', '127.0.0.1');
    modified = true;
    totalPatchesApplied++;
  }
  if (content.includes('auth.target.com')) {
    content = content.replaceAll('auth.target.com', '127.0.0.1');
    modified = true;
    totalPatchesApplied++;
  }
  if (content.includes('shop.target.com')) {
    content = content.replaceAll('shop.target.com', '127.0.0.1');
    modified = true;
    totalPatchesApplied++;
  }

  return { content, modified };
}

function walk(dir) {
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walk(full);
    } else if (entry.name.endsWith('.js') || entry.name.endsWith('.html')) {
      const orig = fs.readFileSync(full, 'utf8');
      const { content, modified } = patchContent(orig, entry.name);
      if (modified) {
        fs.writeFileSync(full, content, 'utf8');
        totalPatchedFiles++;
      }
    }
  }
}

console.log(`Starting scan and patch on ${distDir}...`);
walk(distDir);
console.log(`\n========================================`);
console.log(`PATCH SUMMARY:`);
console.log(`Files modified: ${totalPatchedFiles}`);
console.log(`Patches applied: ${totalPatchesApplied}`);
console.log(`========================================\n`);

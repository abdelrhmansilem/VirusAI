export interface NoteTemplate {
  id: string;
  name: string;
  filename: string;
  content: string;
}

export const NOTE_TEMPLATES: NoteTemplate[] = [
  {
    id: "finding-poc",
    name: "Vulnerability Finding PoC",
    filename: "notes/findings/poc-finding.md",
    content: `# [VULNERABILITY TITLE]

> **Severity**: High | **CVSS**: 7.5 | **Status**: Validated  
> **Target**: \`https://target.example.com/api/v1/resource\`  
> **Vulnerability Type**: Insecure Direct Object Reference (IDOR) / Broken Access Control  
> **Date**: ${new Date().toISOString().split("T")[0]}  

---

## 1. Summary
[Brief description of the vulnerability and what an adversary can accomplish.]

## 2. Business Impact
- Unauthorized data access / tampering
- Privilege escalation
- Impacted data classification: Confidential PII

---

## 3. Steps to Reproduce
1. Authenticate as low-privileged operator (User A).
2. Intercept request to \`/api/v1/profile/1042\` using the VirusAI browser proxy (\`127.0.0.1:8791\`).
3. Modify the identifier parameter to target User B (\`1043\`).
4. Forward the modified request and observe HTTP 200 containing full profile records.

---

## 4. Proof of Concept (HTTP Exchange)

### Request
\`\`\`http
GET /api/v1/profile/1043 HTTP/1.1
Host: target.example.com
Authorization: Bearer <USER_A_TOKEN>
User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) VirusAI/1.0
Accept: application/json
\`\`\`

### Response
\`\`\`http
HTTP/1.1 200 OK
Content-Type: application/json; charset=utf-8
Content-Length: 342

{
  "id": 1043,
  "username": "victim_user",
  "email": "victim@example.com",
  "role": "admin",
  "apiKey": "sec_live_94f83b2a1c0"
}
\`\`\`

---

## 5. Evidence & Screenshots
<!-- Paste screenshots here or capture via Browser Camera icon -->
<!-- Example: ![Proof of Concept](./img/screenshot-1.png) -->

---

## 6. Remediation & Fix Recommendation
- Enforce server-side session-based object ownership checks on all entity lookups.
- Never rely on client-supplied ID parameters without validating tenant authorization.
`,
  },
  {
    id: "target-recon",
    name: "Target Recon & Attack Surface",
    filename: "notes/recon/target-recon.md",
    content: `# Target Recon & Attack Surface

> **Project / Target**: \`target.example.com\`  
> **Date Started**: ${new Date().toISOString().split("T")[0]}  
> **Scope Status**: Hard Scope Enforced  

---

## 1. Scope Rules
- **Allowed Hosts**: \`*.target.example.com\`, \`api.target.com\`
- **Out of Scope**: Third-party integrations, \`status.target.com\`

---

## 2. Technology Fingerprint
- **Web Server / Reverse Proxy**: Nginx / Cloudflare
- **Application Framework**: Next.js / Node.js backend
- **Authentication**: JWT in \`HttpOnly\` cookies + Bearer header
- **Database**: PostgreSQL
- **Key Headers**: \`X-Frame-Options: DENY\`, \`Content-Security-Policy: ...\`

---

## 3. Discovered Endpoints & Attack Vectors
| Endpoint | Method | Auth Required | Potential Risk | Notes |
|---|---|---|---|---|
| \`/api/v1/auth/login\` | POST | No | Rate Limiting, Brute Force | Captcha absent |
| \`/api/v1/users/export\` | GET | Yes | SSRF, IDOR | Accepts export format parameter |
| \`/api/v1/webhooks\` | POST | Admin | SSRF, Second-Order Injection | Validates destination URL? |

---

## 4. Observations & Notes
- Review GraphQL endpoint at \`/graphql\` for introspection.
- Test JWT signature manipulation (none algorithm / key confusion).
`,
  },
  {
    id: "methodology-checklist",
    name: "Web Security Methodology Checklist",
    filename: "notes/checklists/security-checklist.md",
    content: `# Web Application Security Checklist

- [ ] **1. Information Gathering & Recon**
  - [ ] Subdomain enumeration & DNS brute forcing
  - [ ] Port scanning & service identification
  - [ ] Technology stack fingerprinting & WAF detection
  - [ ] Hidden directories & parameter discovery (fuzzing)

- [ ] **2. Authentication & Session Security**
  - [ ] Username enumeration via error messages or response timing
  - [ ] Brute-force & credential stuffing defenses
  - [ ] Password reset token randomness & expiration
  - [ ] JWT security (signature verification, weak secret, algorithm confusion)
  - [ ] Session fixation & proper invalidation on logout

- [ ] **3. Authorization & Access Control**
  - [ ] Horizontal Privilege Escalation (IDOR on users, orders, resources)
  - [ ] Vertical Privilege Escalation (admin endpoints accessible to low-priv users)
  - [ ] Method tampering (e.g. GET instead of POST)

- [ ] **4. Injection & Server-Side Vulnerabilities**
  - [ ] SQL Injection (Blind, Error-based, Time-based)
  - [ ] Server-Side Request Forgery (SSRF) to internal metadata / services
  - [ ] Command Injection in file processing / system utilities
  - [ ] Server-Side Template Injection (SSTI)

- [ ] **5. Client-Side & API Security**
  - [ ] Cross-Site Scripting (Reflected, Stored, DOM XSS)
  - [ ] Cross-Origin Resource Sharing (CORS) misconfigurations
  - [ ] Rate limiting on sensitive endpoints
`,
  },
];

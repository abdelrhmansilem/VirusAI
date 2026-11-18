const { chromium } = require("d:/programming/Tools/mcp/playwright/node_modules/playwright");

(async () => {
  const browser = await chromium.launch({
    executablePath: "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
    headless: true,
  });
  const page = await browser.newPage();
  page.on("console", (msg) => console.log("PAGE CONSOLE:", msg.type(), msg.text()));
  page.on("pageerror", (err) => console.log("PAGE ERROR:", err.message));

  await page.goto("http://127.0.0.1:8790/function/browser/", { waitUntil: "networkidle" });
  console.log("Opened browser page.");

  // Check tabs
  const initialIframes = await page.$$eval("iframe", (frames) => frames.map((f) => f.src));
  console.log("Initial iframes:", initialIframes);

  // Click "+ New Tab"
  const buttons = await page.$$("button");
  for (const btn of buttons) {
    const text = await btn.innerText();
    if (text.includes("New Tab")) {
      await btn.click();
      console.log("Clicked New Tab button!");
      break;
    }
  }

  await page.waitForTimeout(1000);

  // Find address inputs
  const inputs = await page.$$("input");
  console.log("Inputs found:", inputs.length);
  for (const input of inputs) {
    const ph = await input.getAttribute("placeholder");
    console.log("Input placeholder:", ph);
  }

  // Type into the active input
  const activeInput = inputs[inputs.length - 1];
  await activeInput.fill("https://reelzatk.com");
  console.log("Filled input with https://reelzatk.com");

  await activeInput.press("Enter");
  console.log("Pressed Enter key on input");

  await page.waitForTimeout(4000);

  const finalIframes = await page.$$eval("iframe", (frames) => frames.map((f) => f.src));
  console.log("Final iframes:", finalIframes);

  // Check iframe contents
  const frameContents = await page.evaluate(() => {
    const iframes = Array.from(document.querySelectorAll("iframe"));
    return iframes.map((f) => {
      try {
        return f.contentDocument && f.contentDocument.body
          ? f.contentDocument.body.innerText.substring(0, 300)
          : "no-body-or-cross-origin";
      } catch (e) {
        return "error: " + e.message;
      }
    });
  });
  console.log("Frame text contents:", frameContents);

  await browser.close();
})();

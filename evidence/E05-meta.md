# E05 — OG/Twitter meta tags

Added to <head> of WebLandingPage/index.html:
- og:title, og:description, og:image (https://virusai-web.vercel.app/assets/og-image.png, 1200x630), og:url (https://virusai-web.vercel.app/)
- twitter:card=summary_large_image, twitter:title, twitter:description, twitter:image (https://virusai-web.vercel.app/assets/og-image.png)
- canonical link (https://virusai-web.vercel.app/)
- favicon links (/favicon.ico + assets/logo.svg)

og-image.png is an existing 1200x630 image (assets/og-image.png).

Exact meta lines:
  <link rel="canonical" href="https://virusai-web.vercel.app/">
  <meta property="og:image" content="https://virusai-web.vercel.app/assets/og-image.png">
  <meta property="og:image:width" content="1200">
  <meta property="og:image:height" content="630">
  <meta property="og:url" content="https://virusai-web.vercel.app/">
  <meta name="twitter:image" content="https://virusai-web.vercel.app/assets/og-image.png">

Live host verification (curl):
  GET https://virusai-web.vercel.app/ -> 200
  GET https://virusai-web.vercel.app/favicon.ico -> 404 (local changes not deployed yet)
  GET https://virusai-web.vercel.app/assets/og-image.png -> 404 (local changes not deployed yet)

Note: /favicon.ico and /assets/og-image.png currently return 404 on the LIVE host because
the local changes are not deployed yet. They exist locally and will resolve after deployment.
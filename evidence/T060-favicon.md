# T060 — Favicon /favicon.ico 200

Served WebLandingPage with `py -3 -m http.server 8899`.
curl -s -o NUL -w "%{http_code}" http://127.0.0.1:8899/ -> 200
curl -s -o NUL -w "%{http_code}" http://127.0.0.1:8899/favicon.ico -> 200
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

func main() {
	name := env("SERVER_NAME", "server")
	color := env("COLOR", "#b4df37")
	port := env("PORT", "8080")
	hostname, _ := os.Hostname()

	var hits int64

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&hits, 1)

		sess := cookie(r, "session")
		if sess == "(none)" {
			sess = newSession()
			http.SetCookie(w, &http.Cookie{Name: "session", Value: sess, Path: "/"})
		}
		log.Printf("%s handled request #%d (cookie session=%q)", name, n, sess)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html>
		<html lang="en"><head><meta charset="utf-8">
		<meta name="color-schema" content="dark">
		<title>%[1]s</title>
		<style>
		:root{color-scheme:dark}
	
		body{margin:0;min-height:100vh;display:grid;place-items:center;
    background:#0d1117;color:#c9d1d9;
    font:14px/1.6 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}

		.card{width:min(560px,90vw);background:#161b22;border:1px solid □#30363d;
    border-left:4px solid %[2]s;border-radius:8px;padding:24px 28px}

		.name{display:flex;align-items:center;gap:10px;font-size:1.5rem;font-weight:700;color:#f0f6fc}

		.dot{width:12px;height:12px;border-radius:50%%;background:%[2]s}

		table{width:100%%;border-collapse:collapse;margin-top:18px}

		td{padding:6px 0;border-top:1px solid □#21262d;vertical-align:top}

		td.k{color:#8b949e;width:120px}

		td.v{color:#c9d1d9}

		code{color:#79c0ff}
		</style></head>

		<body>
				<div class="card">
						<div class="name"><span class="dot"></span>%[7]s</div>

						<table>
								<tr><td class="k">hits</td><td class="v"><code>%[3]d</code></td></tr>
								<tr><td class="k">session</td><td class="v"><code>%[4]s</code></td></tr>
								<tr><td class="k">request</td><td class="v"><code>%[5]s %[6]s</code></td></tr>
								<tr><td class="k">host</td><td class="v"><code>%[7]s</code></td></tr>
								<tr><td class="k">time</td><td class="v"><code>%[8]s</code></td></tr>
						</table>
				</div>
		</body></html>`,
			name, color, n, sess, r.Method, r.URL.Path, hostname, time.Now().Format("15:04:05.000"))
	})

	log.Printf("%s listening on :%s", name, port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newSession() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func cookie(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return "(none)"
}

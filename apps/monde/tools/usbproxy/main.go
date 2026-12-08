// usbproxy is a test-only HTTPS CONNECT proxy for the tablet: it lets the
// backend reach the Anthropic API over the USB link while the tablet has
// no Wi-Fi. It only tunnels to api.anthropic.com:443; TLS stays end to end,
// so the proxy never sees the key or the traffic.
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

const allowed = "api.anthropic.com:443"

func main() {
	addr := flag.String("listen", "10.11.99.8:8898", "address to listen on (USB side)")
	flag.Parse()
	log.Printf("tunnelling to %s on %s", allowed, *addr)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		up, err := net.DialTimeout("tcp", allowed, 10*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			up.Close()
			return
		}
		down, _, err := hj.Hijack()
		if err != nil {
			up.Close()
			return
		}
		_, _ = down.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
		log.Printf("tunnel open for %s", r.RemoteAddr)
		go func() { _, _ = io.Copy(up, down); up.Close() }()
		_, _ = io.Copy(down, up)
		down.Close()
	})))
}

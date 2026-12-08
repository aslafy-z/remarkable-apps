// Command talosconfig writes a talosconfig for the tablet, signed locally
// with the Talos OS CA of a secrets bundle, for one role only. Nothing is
// sent to the cluster.
//
// Usage: talosconfig -secrets secrets.yaml -endpoint <address> -out file
package main

import (
	"flag"
	"log"
	"time"

	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	"github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

func main() {
	bundlePath := flag.String("secrets", "", "Talos secrets bundle (talosctl gen secrets format)")
	endpoint := flag.String("endpoint", "", "Talos API endpoint the tablet dials")
	roleName := flag.String("role", "os:reader", "role of the client certificate")
	contextName := flag.String("context", "lookout", "context name")
	out := flag.String("out", "", "output file")
	ttl := flag.Duration("ttl", 365*24*time.Hour, "certificate lifetime")
	flag.Parse()
	if *bundlePath == "" || *endpoint == "" || *out == "" {
		flag.Usage()
		log.Fatal("missing flag")
	}
	if *roleName == string(role.Admin) {
		log.Fatal("refusing to write an os:admin config for the tablet")
	}
	roles, unknown := role.Parse([]string{*roleName})
	if len(unknown) > 0 {
		log.Fatalf("unknown role %v", unknown)
	}
	bundle, err := secrets.LoadBundle(*bundlePath)
	if err != nil {
		log.Fatal(err)
	}
	bundle.Clock = secrets.NewFixedClock(time.Now())
	crt, err := bundle.GenerateTalosAPIClientCertificateWithTTL(roles, *ttl)
	if err != nil {
		log.Fatal(err)
	}
	cfg := clientconfig.NewConfig(*contextName, []string{*endpoint}, bundle.Certs.OS.Crt, crt)
	if err := cfg.Save(*out); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s with role %s, valid %s", *out, *roleName, *ttl)
}

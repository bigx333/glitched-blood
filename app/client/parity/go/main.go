// The original's side of app/client/parity: run.sh puts it in a copy of the original's module.
package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"glitched-nova/internal/client"
	"glitched-nova/internal/protocol"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	dir := os.Args[2]
	cache := filepath.Join(dir, client.ClientModelsCacheFileName)
	store := client.NewHubStore(dir, nil)
	switch os.Args[1] {
	case "write":
		_, err := store.Save(client.HubProfile{ID: "11111111-2222-4333-8444-555555555555", Name: "Büro <1> & \"co\"", Address: "https://vps.example.com/nova/", TokenHeader: "X-Nova-Token", HostID: "h1", CreatedAt: time.Unix(0, 1_766_000_000_123_456_000).UTC()}, "tok<en>&1")
		must(err)
		_, err = store.Save(client.HubProfile{ID: "b", Address: "10.0.0.2:3773", Hostname: "box", CreatedAt: time.Unix(1_766_000_001, 0).UTC()}, "t2")
		must(err)
		must(store.SetActive("b"))
		must(client.SaveProviderCache(cache, "hub-1", []protocol.ProviderInfo{{ID: "claude", Name: "Claude <Code>", Available: true, DefaultModel: "m1", Models: []protocol.ModelInfo{{ID: "m1", ProviderID: "claude", Name: "M1", Enabled: true}}}}))
	case "again":
		all, active, err := store.List()
		must(err)
		for _, p := range all {
			if p.ID != client.LocalHubID {
				tok, err := store.TokenFor(p.ID)
				must(err)
				_, err = store.Save(p, tok)
				must(err)
			}
		}
		must(store.SetActive(active))
		ps, _ := client.LoadProviderCache(cache, "hub-1")
		must(client.SaveProviderCache(cache, "hub-1", ps))
	case "mdns":
		p, err := client.EncodeMDNSResponse(client.MDNSAnnouncement{Name: "Mac Büro.local", HostID: "h-1", Port: 28480, TailscaleDNS: "mac.tail1.ts.net", TailscaleIP: "100.64.0.9", TailscaleURL: "https://mac.tail1.ts.net", LANIP: "192.168.1.4", Version: "0.1.0"}, 120)
		must(err)
		fmt.Println(hex.EncodeToString(p))
	case "read":
		raw, err := hex.DecodeString(os.Args[2])
		must(err)
		a, ok := client.ParseMDNSResponse(raw, "9.9.9.9")
		if !ok {
			os.Exit(1)
		}
		fmt.Printf("%s|%s|%s|%d|%s|%s|%s|%s|%s|%v\n", a.Instance, a.Name, a.HostID, a.Port, a.TailscaleDNS, a.TailscaleIP, a.TailscaleURL, a.LANIP, a.Version, a.PairingMode)
	}
}

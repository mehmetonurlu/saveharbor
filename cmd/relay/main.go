// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// SaveHarbor röle sunucusu (Linux). Doğrudan bağlanamayan oyuncuların şifreli
// WireGuard paketlerini körlemesine iletir; ayrıca STUN sunucusu gibi davranır.
//
// Setup (Oracle Cloud Always Free, Ubuntu): cmd/relay/SETUP.txt
package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"strings"

	"saveharbor/internal/p2p"
	"saveharbor/internal/relaysrv"
)

func main() {
	listen := flag.String("listen", ":47840", "UDP dinleme adresi")
	secretFile := flag.String("secret-file", "/etc/saveharbor-relay/secret", "ticket secret (≥32 random bytes)")
	keyFile := flag.String("key-file", "/etc/saveharbor-relay/key", "X25519 private key (64 hex chars; create with -genkey)")
	project := flag.String("project", "plucky-tract-516617-i2", "Firebase project id")
	genkey := flag.Bool("genkey", false, "print a new private key and its public key, then exit")
	flag.Parse()

	if *genkey {
		priv, pub, err := p2p.GenerateRelayKey()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("private (put in %s): %s\npublic  (put in Firebase cfg/net/relays/N/k): %s\n", *keyFile, hex.EncodeToString(priv[:]), hex.EncodeToString(pub[:]))
		return
	}

	secret, err := os.ReadFile(*secretFile)
	if err != nil {
		log.Fatalf("couldn't read the secret: %v (create it: head -c 48 /dev/urandom | base64 > %s)", err, *secretFile)
	}
	secret = []byte(strings.TrimSpace(string(secret)))
	if len(secret) < 32 {
		log.Fatal("the secret must be at least 32 bytes")
	}
	kb, err := os.ReadFile(*keyFile)
	if err != nil {
		log.Fatalf("couldn't read the key: %v (create it: saveharbor-relay -genkey)", err)
	}
	key, err := p2p.ParseRelayKey(strings.TrimSpace(string(kb)))
	if err != nil {
		log.Fatal("the key file must hold 64 hex characters")
	}
	pub, err := p2p.RelayPublic(key)
	if err != nil {
		log.Fatal(err)
	}
	addr, err := net.ResolveUDPAddr("udp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	c, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatal(err)
	}
	c.SetReadBuffer(4 << 20)
	c.SetWriteBuffer(4 << 20)
	srv := relaysrv.NewServer(relaysrv.DefaultConfig(secret, key, &relaysrv.FirebaseVerifier{ProjectID: *project}))
	log.Printf("SaveHarbor relay on %s, public key %s", c.LocalAddr(), hex.EncodeToString(pub[:]))
	log.Fatal(srv.Serve(osConn{c}))
}

type osConn struct{ *net.UDPConn }

func (o osConn) LocalAddrPort() netip.AddrPort {
	return o.UDPConn.LocalAddr().(*net.UDPAddr).AddrPort()
}

var _ p2p.PacketConn = osConn{}

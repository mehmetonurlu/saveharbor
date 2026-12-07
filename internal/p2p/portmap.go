// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"

	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// NewPortMapper modemde port açar: önce NAT-PMP (gateway biliniyorsa), sonra UPnP IGD.
// gateway nil olabilir.
func NewPortMapper(gateway func() netip.Addr) PortMapper {
	return &osMapper{gateway: gateway}
}

type osMapper struct{ gateway func() netip.Addr }

func (o *osMapper) Map(ctx context.Context, port uint16, life time.Duration) (netip.AddrPort, func(), error) {
	if o.gateway != nil {
		if gw := o.gateway(); gw.IsValid() {
			if ext, rel, err := natpmpMap(ctx, gw, port, life); err == nil {
				return ext, rel, nil
			}
		}
	}
	return upnpMap(ctx, port, life)
}

// --- NAT-PMP (RFC 6886) ---

func natpmpCall(ctx context.Context, gw netip.Addr, req []byte, wantOp byte) ([]byte, error) {
	c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(gw, 5351)))
	if err != nil {
		return nil, err
	}
	defer c.Close()
	buf := make([]byte, 64)
	for wait := 250 * time.Millisecond; wait <= time.Second; wait *= 2 {
		if _, err := c.Write(req); err != nil {
			return nil, err
		}
		dl := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(dl) {
			dl = d
		}
		c.SetReadDeadline(dl)
		n, err := c.Read(buf)
		if err == nil && n >= 8 && buf[1] == wantOp {
			if rc := binary.BigEndian.Uint16(buf[2:]); rc != 0 {
				return nil, i18n.Errf("NAT-PMP error %d", rc)
			}
			return buf[:n], nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, i18n.E("no NAT-PMP answer")
}

func natpmpMap(ctx context.Context, gw netip.Addr, port uint16, life time.Duration) (netip.AddrPort, func(), error) {
	r, err := natpmpCall(ctx, gw, []byte{0, 0}, 128)
	if err != nil || len(r) < 12 {
		return netip.AddrPort{}, nil, i18n.E("no NAT-PMP")
	}
	ip := netip.AddrFrom4([4]byte(r[8:12]))
	req := []byte{0, 1, 0, 0}
	req = binary.BigEndian.AppendUint16(req, port)
	req = binary.BigEndian.AppendUint16(req, port)
	req = binary.BigEndian.AppendUint32(req, uint32(life/time.Second))
	r, err = natpmpCall(ctx, gw, req, 129)
	if err != nil || len(r) < 16 {
		return netip.AddrPort{}, nil, i18n.E("no NAT-PMP mapping")
	}
	ext := binary.BigEndian.Uint16(r[10:])
	rel := func() {
		del := []byte{0, 1, 0, 0}
		del = binary.BigEndian.AppendUint16(del, port)
		del = append(del, 0, 0, 0, 0, 0, 0)
		c, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		natpmpCall(c, gw, del, 129)
	}
	return netip.AddrPortFrom(ip, ext), rel, nil
}

// --- UPnP IGD ---

func parseSSDP(resp []byte) string {
	for _, line := range strings.Split(string(resp), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type igdService struct {
	Type    string `xml:"serviceType"`
	Control string `xml:"controlURL"`
}
type igdDevice struct {
	Services []igdService `xml:"serviceList>service"`
	Devices  []igdDevice  `xml:"deviceList>device"`
}
type igdRoot struct {
	URLBase string    `xml:"URLBase"`
	Device  igdDevice `xml:"device"`
}

func findWAN(d igdDevice) (igdService, bool) {
	for _, s := range d.Services {
		if strings.Contains(s.Type, "WANIPConnection") || strings.Contains(s.Type, "WANPPPConnection") {
			return s, true
		}
	}
	for _, c := range d.Devices {
		if s, ok := findWAN(c); ok {
			return s, true
		}
	}
	return igdService{}, false
}

// parseIGD cihaz açıklamasından WAN bağlantı servisinin kontrol adresini çıkarır.
func parseIGD(desc []byte, location string) (control, svcType string, err error) {
	var r igdRoot
	if err := xml.Unmarshal(desc, &r); err != nil {
		return "", "", err
	}
	s, ok := findWAN(r.Device)
	if !ok {
		return "", "", i18n.E("no WAN service")
	}
	base := location
	if r.URLBase != "" {
		base = r.URLBase
	}
	bu, err := url.Parse(base)
	if err != nil {
		return "", "", err
	}
	cu, err := bu.Parse(strings.TrimSpace(s.Control))
	if err != nil {
		return "", "", err
	}
	return cu.String(), strings.TrimSpace(s.Type), nil
}

// soapValue SOAP cevabından bir etiketin değerini alır.
func soapValue(body []byte, tag string) string {
	open := []byte("<" + tag + ">")
	i := bytes.Index(body, open)
	if i < 0 {
		return ""
	}
	rest := body[i+len(open):]
	j := bytes.Index(rest, []byte("</"+tag+">"))
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(string(rest[:j]))
}

func soap(ctx context.Context, control, svc, action, args string) ([]byte, error) {
	body := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" ` +
		`s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + svc + `">` +
		args + `</u:` + action + `></s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, "POST", control, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+svc+"#"+action+`"`)
	cl := &http.Client{Transport: &http.Transport{Proxy: nil}}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != 200 {
		return b, fmt.Errorf("UPnP %s: %d %s", action, resp.StatusCode, soapValue(b, "errorCode"))
	}
	return b, nil
}

func upnpMap(ctx context.Context, port uint16, life time.Duration) (netip.AddrPort, func(), error) {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:2", "urn:schemas-upnp-org:device:InternetGatewayDevice:1"} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + st + "\r\n\r\n"
		c.WriteToUDP([]byte(msg), dst)
	}
	c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	buf := make([]byte, 2048)
	var location string
	for location == "" {
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			break
		}
		location = parseSSDP(buf[:n])
	}
	c.Close()
	if location == "" {
		return netip.AddrPort{}, nil, i18n.E("no UPnP router found")
	}
	lu, err := url.Parse(location)
	if err != nil || lu.Hostname() == "" {
		return netip.AddrPort{}, nil, i18n.E("bad UPnP address")
	}
	if ip, err := netip.ParseAddr(lu.Hostname()); err != nil || !ip.IsPrivate() {
		return netip.AddrPort{}, nil, i18n.E("the UPnP router isn't on the local network") // güvenlik: sadece yerel ağ
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", location, nil)
	cl := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 2 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	desc, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	resp.Body.Close()
	control, svc, err := parseIGD(desc, location)
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	// modeme giden yerel adresimiz
	dc, err := net.Dial("udp4", lu.Host)
	if err != nil {
		dc, err = net.Dial("udp4", lu.Hostname()+":80")
		if err != nil {
			return netip.AddrPort{}, nil, err
		}
	}
	local := dc.LocalAddr().(*net.UDPAddr).IP.String()
	dc.Close()
	add := func(ext uint16) error {
		_, err := soap(ctx, control, svc, "AddPortMapping", fmt.Sprintf(
			"<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>"+
				"<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled>"+
				"<NewPortMappingDescription>SaveHarbor</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>",
			ext, port, local, int(life/time.Second)))
		return err
	}
	ext := port
	if err := add(ext); err != nil {
		ext = 40000 + port%20000
		if err := add(ext); err != nil {
			return netip.AddrPort{}, nil, err
		}
	}
	b, err := soap(ctx, control, svc, "GetExternalIPAddress", "")
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	ip, err := netip.ParseAddr(soapValue(b, "NewExternalIPAddress"))
	if err != nil {
		return netip.AddrPort{}, nil, i18n.E("no UPnP external IP")
	}
	rel := func() {
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		soap(c, control, svc, "DeletePortMapping", fmt.Sprintf(
			"<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>", ext))
	}
	return netip.AddrPortFrom(ip, ext), rel, nil
}

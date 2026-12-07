// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package p2p

import "testing"

func TestUPnPParse(t *testing.T) {
	ssdp := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=120\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n" +
		"Location: http://192.168.1.1:5000/rootDesc.xml\r\nSERVER: Linux UPnP/1.1\r\n\r\n"
	loc := parseSSDP([]byte(ssdp))
	if loc != "http://192.168.1.1:5000/rootDesc.xml" {
		t.Fatal(loc)
	}
	desc := `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:Layer3Forwarding:1</serviceType><controlURL>/ctl/L3F</controlURL></service></serviceList>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
<controlURL>/ctl/IPConn</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`
	ctl, svc, err := parseIGD([]byte(desc), loc)
	if err != nil || ctl != "http://192.168.1.1:5000/ctl/IPConn" || svc != "urn:schemas-upnp-org:service:WANIPConnection:1" {
		t.Fatal(ctl, svc, err)
	}
	resp := `<?xml version="1.0"?><s:Envelope><s:Body><u:GetExternalIPAddressResponse xmlns:u="x">` +
		`<NewExternalIPAddress>85.105.1.2</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`
	if v := soapValue([]byte(resp), "NewExternalIPAddress"); v != "85.105.1.2" {
		t.Fatal(v)
	}
	if _, _, err := parseIGD([]byte(`<root><device></device></root>`), loc); err == nil {
		t.Fatal("WAN'sız cihaz kabul edildi")
	}
}

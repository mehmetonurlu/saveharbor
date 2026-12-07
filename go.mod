module saveharbor

go 1.24

require (
	github.com/jchv/go-webview2 v0.0.0
	github.com/jchv/go-winloader v0.0.0
	golang.org/x/crypto v0.37.0
	golang.org/x/net v0.39.0
	golang.org/x/sys v0.33.0
	golang.zx2c4.com/wintun v0.0.0
	golang.zx2c4.com/wireguard v0.0.0
)

require (
	github.com/google/btree v1.1.2 // indirect
	golang.org/x/term v0.31.0 // indirect
	golang.org/x/text v0.24.0 // indirect
	golang.org/x/time v0.7.0 // indirect
	gvisor.dev/gvisor v0.0.0-20250503011706-39ed1f5ac29c // indirect
)

replace (
	github.com/google/btree => ./third_party/stubs/btree
	github.com/jchv/go-webview2 => ./third_party/go-webview2
	github.com/jchv/go-winloader => ./third_party/go-winloader
	golang.org/x/crypto => ./third_party/crypto
	golang.org/x/net => ./third_party/net
	golang.org/x/sys => ./third_party/sys
	golang.org/x/term => ./third_party/stubs/term
	golang.org/x/text => ./third_party/stubs/text
	golang.org/x/time => ./third_party/stubs/xtime
	golang.zx2c4.com/wintun => ./third_party/wintun
	golang.zx2c4.com/wireguard => ./third_party/wireguard
	gvisor.dev/gvisor => ./third_party/stubs/gvisor
)

module zer0hybrid

go 1.22.0

toolchain go1.23.4

require (
	github.com/cloudflare/circl v1.5.0
	zer0devnet v0.0.0
)

require (
	golang.org/x/sys v0.10.0 // indirect
	zer0core v0.0.0 // indirect
)

replace zer0core => ../parte-1/codigo

replace zer0devnet => ../parte-2

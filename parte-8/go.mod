module zer0factory

go 1.22.0

toolchain go1.23.4

require (
	zer0core v0.0.0
	zer0dex v0.0.0
	zer0emission v0.0.0
)

require (
	zer0devnet v0.0.0 // indirect
	zer0ghost v0.0.0 // indirect
	zer0hybrid v0.0.0 // indirect
	zer0vault v0.0.0 // indirect
)

require (
	github.com/cloudflare/circl v1.5.0 // indirect
	golang.org/x/sys v0.10.0 // indirect
)

replace zer0core => ../parte-1/codigo

replace zer0devnet => ../parte-2

replace zer0hybrid => ../parte-3

replace zer0ghost => ../parte-4

replace zer0emission => ../parte-5

replace zer0vault => ../parte-6

replace zer0dex => ../parte-7

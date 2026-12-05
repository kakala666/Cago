module github.com/kakala666/cago

go 1.26.8

replace github.com/lima-vm/lima/v2 => ./third_party/lima

require github.com/lima-vm/lima/v2 v2.0.0-00010101000000-000000000000

require github.com/goccy/go-yaml v1.19.2

require (
	github.com/google/go-cmp v0.7.0 // indirect
	gotest.tools/v3 v3.5.2
)

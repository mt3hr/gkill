module github.com/mt3hr/gkill_example

go 1.26.12

require github.com/mt3hr/gkill/src/server v0.0.0

require (
	github.com/mattn/go-zglob v0.0.8 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/mt3hr/gkill/src/server => ../../../server

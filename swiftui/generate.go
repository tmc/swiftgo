package swiftui

//go:generate go run ../internal/swiftuiprobe/v2gen -manifest ../internal/swiftuiprobe/testdata/v2/operations.json -out supported.gen.go
//go:generate go run ../internal/swiftuiprobe/s1gen -manifest ../internal/swiftuiprobe/testdata/s1/callplans.json -out s1_callplans.gen.go -wrappers-out wrappers.gen.go

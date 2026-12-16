module github.com/theyusa/v4war-plugins/native/mieru

go 1.25

require (
	github.com/enfein/mieru/v3 v3.41.0
	github.com/theyusa/v4war-plugins/native v0.0.0
	google.golang.org/protobuf v1.36.6
)

require (
	github.com/google/btree v1.1.3 // indirect
	golang.org/x/crypto v0.33.0 // indirect
	golang.org/x/sys v0.30.0 // indirect
)

replace github.com/theyusa/v4war-plugins/native => ../

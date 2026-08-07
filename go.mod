module netsentinel

go 1.26.5

require (
	github.com/cilium/ebpf v0.22.0
	github.com/go-chi/chi/v5 v5.0.11
	github.com/google/go-tpm v0.9.8
	github.com/gorilla/websocket v1.5.0
	github.com/mgo-framework/mgo/contracts v0.0.0
	github.com/mgo-framework/mgo/framework v0.0.0
	github.com/phpdave11/gofpdf v1.4.2
	golang.org/x/sys v0.43.0
	google.golang.org/grpc v1.63.2
	google.golang.org/protobuf v1.36.11
	gopkg.in/yaml.v3 v3.0.1
	gorm.io/datatypes v1.2.0
	gorm.io/driver/postgres v1.5.9
	gorm.io/gorm v1.25.10
)

require (
	github.com/go-sql-driver/mysql v1.7.0 // indirect
	github.com/golang/protobuf v1.5.4 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.6.0 // indirect
	github.com/jackc/puddle/v2 v2.2.1 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	golang.org/x/crypto v0.46.0 // indirect
	golang.org/x/net v0.48.0 // indirect
	golang.org/x/sync v0.20.0 // indirect
	golang.org/x/text v0.32.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260803160001-6ac0973c030d // indirect
	gorm.io/driver/mysql v1.4.7 // indirect
)

replace (
	github.com/mgo-framework/mgo/contracts => ../mgo/contracts
	github.com/mgo-framework/mgo/framework => ../mgo/framework
)

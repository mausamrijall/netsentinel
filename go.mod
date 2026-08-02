module netsentinel

go 1.26.5

require (
	github.com/go-chi/chi/v5 v5.0.11
	github.com/gorilla/websocket v1.5.0
	github.com/mgo-framework/mgo/contracts v0.0.0
	github.com/mgo-framework/mgo/framework v0.0.0
	github.com/phpdave11/gofpdf v1.4.2
	gorm.io/datatypes v1.2.0
	gorm.io/driver/postgres v1.5.9
	gorm.io/gorm v1.25.10
	google.golang.org/grpc v1.63.2
	google.golang.org/protobuf v1.33.0
)

require (
	github.com/golang/protobuf v1.5.4 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20230807202519-e669fc113014 // indirect
	github.com/jackc/pgx/v5 v5.6.0 // indirect
	github.com/jackc/puddle/v2 v2.2.1 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	golang.org/x/crypto v0.23.0 // indirect
	golang.org/x/net v0.25.0 // indirect
	golang.org/x/sync v0.7.0 // indirect
	golang.org/x/sys v0.20.0 // indirect
	golang.org/x/text v0.15.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240528184218-531527ca7e6e // indirect
)

replace (
	github.com/mgo-framework/mgo/contracts => ../mgo/contracts
	github.com/mgo-framework/mgo/framework => ../mgo/framework
)

# OpenStack Database Exporter

This is a Prometheus exporter that aims to pull some of the data that is
provided by the [OpenStack Exporter](https://github.com/openstack-exporter/openstack-exporter)
but directly from the database.

## Why?

The existance of this exporter is an OpenStack bug.  At scale, the APIs
become extremely sluggish at operating with large number of API requests.

In addition, certain queries can be done far more effectively directly
without going through many different API calls.  The goal of this exporter
is to be operator-facing and providing high performance for large scale
clouds.

## Requirements
* SQLC: We use SQL to query data from the openstack dbs and sqlc to generate Golang code. Install the correct version by checking the `.go` files in internal/db. (1.30.0). Refer to: https://docs.sqlc.dev/en/latest/overview/install.html
* Golang: Install Go 1.25.2 

## Usage
### Testing SQL Queries
To test db queries, there are various ways. 

#### PXC Pods in K8s Cluster
In the K8s cluster enter PXC pods and run queries directly in the cluster.
```
$ kubectl -n database exec -it openstack-db-pxc-db-pxc-1 -c pxc -- bash
bash-4.4$ mysql -uroot --password=$MYSQL_ROOT_PASSWORD
mysql: [Warning] Using a password on the command line interface can be insecure.
mysql> use neutron; show tables\G
...
```
For keystone queries, enter the keystone PXC pod

#### Locally
* Have mysql and podman/docker installed locally (work environment / Macbook)
Use:
```
kubectl -n database exec openstack-db-pxc-db-pxc-0 -c pxc -- bash -lc 'mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --all-databases --single-transaction --quick --skip-lock-tables --set-gtid-purged=OFF' > openstack.sql

kubectl -n database exec keystone-db-pxc-db-pxc-0 -c pxc -- bash -lc 'mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --all-databases --single-transaction --quick --skip-lock-tables --set-gtid-purged=OFF' > keystone.sql
```
For the `openstack.sql` file, edit the file and prepend at the correct spot.
```
DROP TABLE IF EXISTS `mysql`.`global_priv`;
DROP VIEW IF EXISTS `mysql`.`user`;
```
Then run:
```
podman run --name openstack-db -e MYSQL_ROOT_PASSWORD=pass -p 3306:3306 -d mariadb:latest
mysql -h 127.0.0.1 -P 3306 -uroot -ppass < openstack.sql
mysql -h 127.0.0.1 -P 3306 -uroot -ppass < keystone.sql
```
Now you can run SQL queries inside your local db.

### Testing the exporter
* Recommended to test it locally via a running openstack db, see previous section for this.
* You can also use devstack, only difference will be the flags!
After you change the SQL queries, run:
```
sqlc generate . 
```
At the root of the repo, will update the generate `.go` files and make them accessible for you to implement the new metrics.
After you implemented the new metrics, compile the binary
```
go build -ldflags "\
  -X github.com/prometheus/common/version.Branch=$(git rev-parse --abbrev-ref HEAD) \
  -X github.com/prometheus/common/version.Version=dev \
" ./cmd/openstack-database-exporter
```
Run it in a new terminal session or screen 
```
./openstack-database-exporter \
    --octavia.database-url=mysql://root:pass@localhost:3306/octavia \
    --neutron.database-url=mysql://root:pass@localhost:3306/neutron \
    --nova.database-url=mysql://root:pass@localhost:3306/nova \
    --nova-api.database-url=mysql://root:pass@localhost:3306/nova_api \
    --keystone.database-url=mysql://root:pass@localhost:3306/keystone \
    --glance.database-url=mysql://root:pass@localhost:3306/glance \
    --placement.database-url=mysql://root:pass@localhost:3306/placement \
    --cinder.database-url=mysql://root:pass@localhost:3306/cinder \
    --os-client-config=$OS_CLOUD_YAML
    --services volume 
    --services network
```

If you decide to run it in devstack, the flags change:
```
./openstack-database-exporter --neutron.database-url=mysql+pymysql://root:$OS_PASSWORD@localhost/neutron 
```
* OS_PASSWORD you get from `source devstack/openrc admin admin`

### Deployment
Our SWITCH Vexxhost exporter is on branch `dev-api`, to test your feature, make a new branch and push it.
Then on `e2-custom-images`, in the Dockerfile, do a git checkout into the commit hash of the latest commit of your feature branch. Then just update the image.

### Make
For simple dev purposes and local running, feel free to use make
```
make build
make run
```
To run with disabled metrics use:
```
make run DISABLE="cinder_volume_gb cinder_volumes"
```
* Equivalent to running it with flags `-d cinder_volume_gb -d cinder_volumes`

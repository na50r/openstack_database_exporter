.SILENT:

build:
	go build -ldflags "\
		-X github.com/prometheus/common/version.Branch=$(shell git rev-parse --abbrev-ref HEAD) \
		-X github.com/prometheus/common/version.Version=dev \
	" ./cmd/openstack-database-exporter

run:
	./openstack-database-exporter \
		--octavia.database-url=mysql://root:pass@localhost:3306/octavia \
		--neutron.database-url=mysql://root:pass@localhost:3306/neutron \
		--nova.database-url=mysql://root:pass@localhost:3306/nova \
		--nova-api.database-url=mysql://root:pass@localhost:3306/nova_api \
		--keystone.database-url=mysql://root:pass@localhost:3306/keystone \
		--glance.database-url=mysql://root:pass@localhost:3306/glance \
		--placement.database-url=mysql://root:pass@localhost:3306/placement \
		--cinder.database-url=mysql://root:pass@localhost:3306/cinder \
		--os-client-config=$(OS_CLOUD_YAML) \
		--services volume \
		--services network \
		--dynamic-queries \
		--log.level=debug \
		$(foreach d,$(DISABLE),-d $(d))

run2:
	./openstack-database-exporter \
		--octavia.database-url=mysql://root:pass@localhost:3307/octavia \
		--neutron.database-url=mysql://root:pass@localhost:3307/neutron \
		--nova.database-url=mysql://root:pass@localhost:3307/nova \
		--nova-api.database-url=mysql://root:pass@localhost:3307/nova_api \
		--keystone.database-url=mysql://root:pass@localhost:3307/keystone \
		--glance.database-url=mysql://root:pass@localhost:3307/glance \
		--placement.database-url=mysql://root:pass@localhost:3307/placement \
		--cinder.database-url=mysql://root:pass@localhost:3307/cinder \
		--os-client-config=$(OS_CLOUD_YAML) \
		--dynamic-queries \
		--services volume \
		--services network \
		--log.level=debug \
		$(foreach d,$(DISABLE),-d $(d))

brun: build run
brun2: build run2
